package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// The database keeps the icon path the day it was written. It still has to
// load once the whole data directory has moved into the group container.
func TestSourceAppIconLoadsAfterTheDataDirMoved(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	before := filepath.Join(root, "before")
	after := filepath.Join(root, "after")

	store, err := Open(ctx, before)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	iconPath, err := store.Blobs().PutAppIcon("com.app.alpha", []byte("icon-bytes"))
	if err != nil {
		t.Fatalf("PutAppIcon failed: %v", err)
	}
	if err := store.UpsertSourceApp(ctx, domain.SourceApp{
		AppID:       "com.app.alpha",
		DisplayName: "AlphaEditor",
		AccentHex:   "#112233",
		IconPath:    iconPath,
		UpdatedAtMs: 1000,
	}); err != nil {
		t.Fatalf("UpsertSourceApp failed: %v", err)
	}
	text := "hello"
	if _, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte(text)),
		Kind:        domain.KindText,
		PlainText:   text,
		SourceAppID: "com.app.alpha",
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte(text)},
		},
	}); err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	if err := os.Rename(before, after); err != nil {
		t.Fatalf("move data dir: %v", err)
	}

	moved, err := Open(ctx, after)
	if err != nil {
		t.Fatalf("Open after move failed: %v", err)
	}
	defer func() { _ = moved.Close() }()

	apps, err := moved.ListSourceApps(ctx)
	if err != nil {
		t.Fatalf("ListSourceApps failed: %v", err)
	}
	if len(apps) != 1 {
		t.Fatalf("expected 1 source app, got %d", len(apps))
	}
	assertIconLoads(t, apps[0].IconPath, after)

	items, err := moved.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips failed: %v", err)
	}
	if len(items) != 1 || items[0].SourceApp == nil {
		t.Fatalf("expected 1 clip with a source app, got %d", len(items))
	}
	assertIconLoads(t, items[0].SourceApp.IconPath, after)
}

func assertIconLoads(t *testing.T, iconPath, dataDir string) {
	t.Helper()
	if !strings.HasPrefix(iconPath, dataDir+string(filepath.Separator)) {
		t.Fatalf("icon path %q is outside the current data dir %q", iconPath, dataDir)
	}
	data, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatalf("read icon %q: %v", iconPath, err)
	}
	if string(data) != "icon-bytes" {
		t.Fatalf("icon content is %q", data)
	}
}

func TestAppIconPathKeepsEmptyEmpty(t *testing.T) {
	if got := NewBlobStore(t.TempDir()).AppIconPath(""); got != "" {
		t.Fatalf("AppIconPath(\"\") = %q", got)
	}
}
