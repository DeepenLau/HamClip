package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/egoist/mygo/transfer"
)

// seedCornerImage stores a 3x2 image whose top-left pixel alone is red.
func seedCornerImage(t *testing.T, store *storage.Store) (domain.ClipItemID, []byte) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	c := domain.Classify(domain.ClipboardProbe{ImageBytes: buf.Bytes(), ImageFormat: "image/png"})
	res, err := store.UpsertClipItem(context.Background(), storage.UpsertClipInput{
		ContentHash:     c.ContentHash,
		Kind:            c.Kind,
		Metadata:        c.Metadata,
		CreatedAtMs:     1000,
		Representations: []storage.RawRepresentation{{Format: "image/png", Data: buf.Bytes()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.ID, buf.Bytes()
}

func TestRotateImageItemTurnsPixelsClockwise(t *testing.T) {
	for _, tc := range []struct {
		turns      int
		w, h, x, y int
	}{
		{1, 2, 3, 1, 0},
		{2, 3, 2, 2, 1},
		{3, 2, 3, 0, 2},
		{-1, 2, 3, 0, 2},
	} {
		svc, store := newUpdateTestService(t)
		id, _ := seedCornerImage(t, store)
		if err := svc.RotateImageItem(context.Background(), id, tc.turns); err != nil {
			t.Fatalf("rotate %d: %v", tc.turns, err)
		}
		item, err := store.GetClipItem(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		meta := item.Metadata.Image
		if meta == nil || meta.PixelWidth != tc.w || meta.PixelHeight != tc.h || !store.Blobs().HasThumb(meta.ThumbHash) {
			t.Fatalf("rotate %d: image meta = %+v", tc.turns, meta)
		}
		rep, _ := ImageRepresentation(item)
		data, err := store.ReadRepresentationData(rep)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if _, g, _, _ := img.At(tc.x, tc.y).RGBA(); g != 0 {
			t.Errorf("rotate %d: red corner is not at %d,%d", tc.turns, tc.x, tc.y)
		}
	}
}

func TestPastingAnImageAsPlainTextKeepsTheImage(t *testing.T) {
	store := openTestStore(t)
	writer := &fakeClipboardWriter{}
	svc, err := NewPasteService(PasteServiceConfig{Store: store, Writer: writer})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := seedCornerImage(t, store)
	if _, err := svc.Paste(context.Background(), PasteRequest{ItemIDs: []domain.ClipItemID{id}, PlainText: true}); err != nil {
		t.Fatal(err)
	}
	if formats := writer.lastWrite(t).Formats(); !slices.Contains(formats, transfer.Format("image/png")) {
		t.Fatalf("formats = %v, want the image", formats)
	}
}

func TestShareItemsExportsImagesAndKeepsTextAndLinks(t *testing.T) {
	ctx := context.Background()
	svc, store := newUpdateTestService(t)
	imageID, data := seedCornerImage(t, store)
	if err := store.RenameClipItem(ctx, imageID, "../a/b: shot"); err != nil {
		t.Fatal(err)
	}
	textID, err := svc.CreateTextItem(ctx, "plain words", nil)
	if err != nil {
		t.Fatal(err)
	}
	linkID, err := svc.CreateTextItem(ctx, "to become a link", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateTextItem(ctx, linkID, "https://example.com/a"); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "share")
	items, err := svc.ShareItems(ctx, []domain.ClipItemID{imageID, textID, linkID}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[1] != (platform.ShareItem{Text: "plain words"}) || items[2] != (platform.ShareItem{URL: "https://example.com/a"}) {
		t.Fatalf("items = %+v", items)
	}
	path := items[0].File
	if filepath.Dir(filepath.Dir(path)) != dir || filepath.Ext(path) != ".png" {
		t.Fatalf("image exported to %q, want a .png one folder below %q", path, dir)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("exported image differs from the stored one (err %v)", err)
	}
}

func TestShareItemsUsesTheStoredImageWhenItsFileCannotBeRead(t *testing.T) {
	ctx := context.Background()
	stored := []byte("\x89PNG stored copy")
	for _, tc := range []struct {
		name     string
		file     string
		mode     os.FileMode
		wantCopy bool
	}{
		{"unreadable image", "shot.png", 0o000, true},
		{"readable image", "shot.png", 0o600, false},
		{"unreadable document", "report.pdf", 0o000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newUpdateTestService(t)
			path := filepath.Join(t.TempDir(), tc.file)
			if err := os.WriteFile(path, []byte("on disk"), tc.mode); err != nil {
				t.Fatal(err)
			}
			if f, err := os.Open(path); err == nil {
				f.Close()
				if tc.mode == 0 {
					t.Skip("file modes do not restrict this user")
				}
			}
			c := domain.Classify(domain.ClipboardProbe{Files: []string{path}})
			res, err := store.UpsertClipItem(ctx, storage.UpsertClipInput{
				ContentHash:     c.ContentHash,
				Kind:            c.Kind,
				PlainText:       c.PlainText,
				Metadata:        c.Metadata,
				CreatedAtMs:     1000,
				Representations: []storage.RawRepresentation{{Format: "image/png", Data: stored}},
			})
			if err != nil {
				t.Fatal(err)
			}

			items, err := svc.ShareItems(ctx, []domain.ClipItemID{res.ID}, filepath.Join(t.TempDir(), "share"))
			switch {
			case tc.wantCopy:
				if err != nil || len(items) != 1 {
					t.Fatalf("items = %+v, err = %v", items, err)
				}
				if got, err := os.ReadFile(items[0].File); err != nil || !bytes.Equal(got, stored) || filepath.Base(items[0].File) != tc.file {
					t.Fatalf("shared %q (read err %v), want the stored copy named %s", items[0].File, err, tc.file)
				}
			case tc.mode == 0:
				if err == nil {
					t.Fatalf("shared %+v, want an error", items)
				}
			default:
				if err != nil || len(items) != 1 || items[0].File != path {
					t.Fatalf("items = %+v, err = %v, want the file itself", items, err)
				}
			}
		})
	}
}
