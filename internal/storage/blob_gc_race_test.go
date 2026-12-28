package storage

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/DeepenLau/HamClip/internal/domain"
)

// A clip's large data reaches the disk before the row that refers to it, so
// a sweep that runs in between must leave it alone.
func TestGCOrphanBlobsSparesClipsBeingWritten(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	stop := make(chan struct{})
	var sweeps sync.WaitGroup
	sweeps.Add(1)
	go func() {
		defer sweeps.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := store.GCOrphanBlobs(ctx); err != nil {
				t.Errorf("GCOrphanBlobs: %v", err)
				return
			}
		}
	}()

	const clips = 150
	hashes := make([]domain.BlobHash, 0, clips)
	for i := range clips {
		data := bytes.Repeat([]byte(fmt.Sprintf("%06d", i)), domain.InlineThresholdBytes/6+1)
		hash := domain.HashBytes(data)
		if _, err := store.UpsertClipItem(ctx, UpsertClipInput{
			ContentHash:     hash,
			Kind:            domain.KindText,
			PlainText:       fmt.Sprintf("clip %d", i),
			Metadata:        domain.ClipMetadata{Text: &domain.TextMeta{}},
			CreatedAtMs:     int64(i + 1),
			Representations: []RawRepresentation{{Format: "text/plain", Data: data}},
		}); err != nil {
			t.Fatalf("UpsertClipItem %d: %v", i, err)
		}
		hashes = append(hashes, hash)
	}
	close(stop)
	sweeps.Wait()

	lost := 0
	for _, hash := range hashes {
		if !store.Blobs().HasBlob(hash) {
			lost++
		}
	}
	if lost > 0 {
		t.Fatalf("%d of %d clips lost their data to the sweep", lost, clips)
	}
}

func TestHoldKeepsUnreferencedFilesUntilRelease(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)
	blobs := store.Blobs()

	old, err := blobs.PutBlob([]byte("written before the hold"))
	if err != nil {
		t.Fatal(err)
	}
	reused, err := blobs.PutBlob([]byte("already on disk"))
	if err != nil {
		t.Fatal(err)
	}

	outer := blobs.Hold()
	inner := blobs.Hold()
	if _, err := blobs.PutBlob([]byte("already on disk")); err != nil {
		t.Fatal(err)
	}
	thumb := domain.HashBytes([]byte("thumb"))
	if err := blobs.PutThumb(thumb, []byte("thumb")); err != nil {
		t.Fatal(err)
	}
	inner()
	inner() // Releasing twice must not end the outer hold.

	if removed, err := store.GCOrphanBlobs(ctx); err != nil || removed != 1 {
		t.Fatalf("sweep during the hold removed %d files, err %v; want only the old one", removed, err)
	}
	if blobs.HasBlob(old) || !blobs.HasBlob(reused) || !blobs.HasThumb(thumb) {
		t.Fatal("the sweep must take the old file and leave the held ones")
	}

	outer()
	if removed, err := store.GCOrphanBlobs(ctx); err != nil || removed != 2 {
		t.Fatalf("sweep after release removed %d files, err %v; want 2", removed, err)
	}
}
