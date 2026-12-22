package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func openTestStore(t *testing.T) *storage.Store {
	t.Helper()
	store, err := storage.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func insertTestLinkItem(t *testing.T, store *storage.Store, rawURL string) domain.ClipItemID {
	t.Helper()
	classified := domain.Classify(domain.ClipboardProbe{
		Formats: []string{"text/plain"},
		Text:    rawURL,
	})
	if !classified.Valid || classified.Kind != domain.KindLink {
		t.Fatalf("expected valid link classification for %q", rawURL)
	}
	res, err := store.UpsertClipItem(context.Background(), storage.UpsertClipInput{
		ContentHash: classified.ContentHash,
		Kind:        classified.Kind,
		PlainText:   classified.PlainText,
		Metadata:    classified.Metadata,
		CreatedAtMs: time.Now().UnixMilli(),
		Representations: []storage.RawRepresentation{
			{Format: "text/plain", Data: []byte(rawURL)},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem: %v", err)
	}
	return res.ID
}

func TestLinkMetaFetcherOfflineMakesZeroRequests(t *testing.T) {
	store := openTestStore(t)
	itemID := insertTestLinkItem(t, store, "https://example.com/article")

	var requests atomic.Int32
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests.Add(1)
			t.Errorf("offline mode must not make HTTP request: %s", req.URL)
			return nil, errors.New("network disabled")
		}),
	}

	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store:      store,
		HTTPClient: client,
		Enabled:    func() bool { return false },
	})
	defer fetcher.Close()

	if err := fetcher.FetchSync(context.Background(), itemID, "https://example.com/article"); err != nil {
		t.Fatalf("FetchSync offline returned error: %v", err)
	}
	if enqueued := fetcher.Enqueue(itemID, "https://example.com/article"); enqueued {
		t.Error("expected Enqueue to return false when disabled")
	}
	fetcher.Wait()

	if requests.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests, got %d", requests.Load())
	}
}

func TestLinkMetaFetcherRejectsUnsafeSchemes(t *testing.T) {
	store := openTestStore(t)
	itemID := insertTestLinkItem(t, store, "https://example.com/valid")

	var requests atomic.Int32
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, errors.New("should not be called")
		}),
	}
	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store:      store,
		HTTPClient: client,
	})
	defer fetcher.Close()

	unsafe := []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"data:text/html,<h1>hi</h1>",
		"ftp://example.com/file.txt",
		"not a url",
		"",
	}
	for _, raw := range unsafe {
		if err := fetcher.FetchSync(context.Background(), itemID, raw); !errors.Is(err, ErrInvalidLinkURL) {
			t.Errorf("FetchSync(%q) err = %v, want ErrInvalidLinkURL", raw, err)
		}
		if fetcher.Enqueue(itemID, raw) {
			t.Errorf("Enqueue(%q) should return false", raw)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests for invalid schemes, got %d", requests.Load())
	}
}

func TestLinkMetaFetcherParsesMetadataAndStoresBlobs(t *testing.T) {
	store := openTestStore(t)

	faviconPNG := encodeTestPNG(t, image.NewNRGBA(image.Rect(0, 0, 16, 16)))
	previewImg := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	previewImg.SetNRGBA(0, 0, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
	previewPNG := encodeTestPNG(t, previewImg)

	mux := http.NewServeMux()
	mux.HandleFunc("/docs/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html>
<html>
<head>
  <!-- <title>Commented Out Title</title> -->
  <script>var s = "<title>Script Title</title>";</script>
  <title>Fallback &amp; Title</title>
  <meta content="OpenPaste   Docs &amp; Guide" property="og:title">
  <meta property="og:image" content="/assets/preview.png">
  <link rel="shortcut icon" href="../icons/fav.png">
</head>
<body><p>Hello</p></body>
</html>`)
	})
	mux.HandleFunc("/icons/fav.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(faviconPNG)
	})
	mux.HandleFunc("/assets/preview.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(previewPNG)
	})
	mux.HandleFunc("/title-only", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<html><head>
			<title>Only HTML Title</title>
			<meta property="og:image" content="javascript:alert(1)">
			<link rel="icon" href="file:///etc/passwd">
		</head></html>`)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	var updatedID atomic.Value
	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store:      store,
		HTTPClient: srv.Client(),
		OnUpdated: func(id domain.ClipItemID) {
			updatedID.Store(id)
		},
	})
	defer fetcher.Close()

	pageURL := srv.URL + "/docs/page"
	itemID := insertTestLinkItem(t, store, pageURL)

	if err := fetcher.FetchSync(context.Background(), itemID, pageURL); err != nil {
		t.Fatalf("FetchSync: %v", err)
	}

	got, err := store.GetClipItem(context.Background(), itemID)
	if err != nil {
		t.Fatalf("GetClipItem: %v", err)
	}
	if got.Metadata.Link == nil {
		t.Fatal("expected Link metadata")
	}
	if got.Metadata.Link.PageTitle != "OpenPaste Docs & Guide" {
		t.Errorf("PageTitle = %q, want %q", got.Metadata.Link.PageTitle, "OpenPaste Docs & Guide")
	}
	if got.Metadata.Link.FaviconHash != domain.HashBytes(faviconPNG) {
		t.Errorf("FaviconHash = %q, want %q", got.Metadata.Link.FaviconHash, domain.HashBytes(faviconPNG))
	}
	if !store.Blobs().HasBlob(got.Metadata.Link.FaviconHash) {
		t.Error("expected favicon blob to be persisted")
	}
	if got.Metadata.Link.PreviewImageHash != domain.HashBytes(previewPNG) {
		t.Errorf("PreviewImageHash = %q, want %q", got.Metadata.Link.PreviewImageHash, domain.HashBytes(previewPNG))
	}
	if !store.Blobs().HasBlob(got.Metadata.Link.PreviewImageHash) {
		t.Error("expected preview image blob to be persisted")
	}
	if updatedID.Load() != itemID {
		t.Errorf("OnUpdated = %v, want %v", updatedID.Load(), itemID)
	}

	found, err := store.SearchClips(context.Background(), domain.SearchQuery{RawText: "Guide"})
	if err != nil {
		t.Fatalf("SearchClips: %v", err)
	}
	if len(found) != 1 || found[0].ID != itemID {
		t.Fatalf("expected FTS search for fetched title to find item %s, got %+v", itemID, found)
	}

	titleOnlyURL := srv.URL + "/title-only"
	itemID2 := insertTestLinkItem(t, store, titleOnlyURL)
	if !fetcher.Enqueue(itemID2, titleOnlyURL) {
		t.Fatal("expected Enqueue to return true")
	}
	fetcher.Wait()

	got2, err := store.GetClipItem(context.Background(), itemID2)
	if err != nil {
		t.Fatalf("GetClipItem 2: %v", err)
	}
	if got2.Metadata.Link.PageTitle != "Only HTML Title" {
		t.Errorf("PageTitle 2 = %q, want %q", got2.Metadata.Link.PageTitle, "Only HTML Title")
	}
	if got2.Metadata.Link.FaviconHash != "" || got2.Metadata.Link.PreviewImageHash != "" {
		t.Errorf("unsafe asset schemes should be ignored, got %+v", got2.Metadata.Link)
	}
}

func TestLinkMetaFetcherRedirectCap(t *testing.T) {
	store := openTestStore(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer srv.Close()

	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store:      store,
		HTTPClient: srv.Client(),
	})
	defer fetcher.Close()

	itemID := insertTestLinkItem(t, store, srv.URL+"/loop")
	if err := fetcher.FetchSync(context.Background(), itemID, srv.URL+"/loop"); err == nil {
		t.Fatal("expected redirect cap error")
	}
}
