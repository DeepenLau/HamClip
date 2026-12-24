package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

func findByText(t *testing.T, store *storage.Store, text string) []domain.ClipItemID {
	t.Helper()
	found, err := store.SearchClips(context.Background(), domain.SearchQuery{RawText: text})
	if err != nil {
		t.Fatal(err)
	}
	var ids []domain.ClipItemID
	for _, card := range found {
		ids = append(ids, card.ID)
	}
	return ids
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func startImageText(t *testing.T, store *storage.Store, recognize TextRecognizer) (*ImageTextService, <-chan struct{}) {
	t.Helper()
	service := NewImageTextService(store, recognize)
	service.pause = 0
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		service.Run(ctx)
		close(stopped)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	return service, stopped
}

func TestImagesAreFoundByTheirText(t *testing.T) {
	pasting, store := newUpdateTestService(t)
	id, original := seedCornerImage(t, store)
	service, _ := startImageText(t, store, func(_ context.Context, image []byte) (string, error) {
		if string(image) == string(original) {
			return " 季度发票 invoice\n", nil
		}
		return "turned", nil
	})

	waitFor(t, "the image already stored", func() bool { return len(findByText(t, store, "发票")) == 1 })
	if text, err := service.Extract(context.Background(), id); err != nil || text != "季度发票 invoice" {
		t.Errorf("Extract = %q, %v", text, err)
	}

	if err := pasting.RotateImageItem(context.Background(), id, 1); err != nil {
		t.Fatal(err)
	}
	service.Wake()
	waitFor(t, "the rotated image", func() bool { return len(findByText(t, store, "turned")) == 1 })
	if found := findByText(t, store, "发票"); len(found) != 0 {
		t.Errorf("still found by the text it had before: %v", found)
	}
}

func TestUnreadableImageIsTriedOnceAndAgainOnRequest(t *testing.T) {
	_, store := newUpdateTestService(t)
	id, _ := seedCornerImage(t, store)
	calls := make(chan struct{}, 10)
	answer := func() (string, error) { return "", errors.New("broken") }
	service, _ := startImageText(t, store, func(context.Context, []byte) (string, error) {
		calls <- struct{}{}
		return answer()
	})
	<-calls
	waitFor(t, "the image to be marked as read", func() bool {
		_, err := store.NextUnreadImage(context.Background())
		return errors.Is(err, storage.ErrNotFound)
	})

	if _, err := service.Extract(context.Background(), id); !errors.Is(err, ErrNoImageText) {
		t.Errorf("Extract = %v, want ErrNoImageText", err)
	}
	if len(calls) != 1 {
		t.Errorf("Extract read the image %d times, want once more", len(calls))
	}
}

func TestReadingImagesStopsWhereItIsUnsupported(t *testing.T) {
	_, store := newUpdateTestService(t)
	seedCornerImage(t, store)
	_, stopped := startImageText(t, store, func(context.Context, []byte) (string, error) {
		return "", platform.ErrUnsupported
	})
	<-stopped
	if _, err := store.NextUnreadImage(context.Background()); err != nil {
		t.Errorf("the image was marked as read: %v", err)
	}
}
