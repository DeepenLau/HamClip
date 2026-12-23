package app

import (
	"context"
	"errors"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

func newUpdateTestService(t *testing.T) (*PasteService, *storage.Store) {
	t.Helper()
	store := openTestStore(t)
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: &fakeClipboardWriter{},
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	return svc, store
}

func TestUpdateTextItemReclassifiesEditedContent(t *testing.T) {
	cases := []struct {
		name     string
		seedKind domain.ClipKind
		seedText string
		seedMeta domain.ClipMetadata
		newText  string
		wantKind domain.ClipKind
		check    func(t *testing.T, item domain.ClipItem)
	}{
		{
			name:     "link edited to another link stays a link",
			seedKind: domain.KindLink,
			seedText: "https://old.example.com/a",
			seedMeta: domain.ClipMetadata{Link: &domain.LinkMeta{URL: "https://old.example.com/a", Host: "old.example.com"}},
			newText:  "https://new.example.org/b",
			wantKind: domain.KindLink,
			check: func(t *testing.T, item domain.ClipItem) {
				if item.Metadata.Link == nil || item.Metadata.Link.Host != "new.example.org" {
					t.Fatalf("link meta = %+v, want the new host", item.Metadata.Link)
				}
			},
		},
		{
			name:     "link edited to prose becomes text",
			seedKind: domain.KindLink,
			seedText: "https://old.example.com/a",
			seedMeta: domain.ClipMetadata{Link: &domain.LinkMeta{URL: "https://old.example.com/a", Host: "old.example.com"}},
			newText:  "just a note now",
			wantKind: domain.KindText,
			check: func(t *testing.T, item domain.ClipItem) {
				if item.Metadata.Link != nil {
					t.Fatalf("link meta survived: %+v", item.Metadata.Link)
				}
				if item.Metadata.Text == nil || item.Metadata.Text.CharCount != len("just a note now") {
					t.Fatalf("text meta = %+v", item.Metadata.Text)
				}
			},
		},
		{
			name:     "color edited to another color stays a color",
			seedKind: domain.KindColor,
			seedText: "#FF0000",
			seedMeta: domain.ClipMetadata{Color: &domain.ColorMeta{Hex: "#FF0000", Red: 1, Alpha: 1}},
			newText:  "rgb(0, 128, 255)",
			wantKind: domain.KindColor,
			check: func(t *testing.T, item domain.ClipItem) {
				if item.Metadata.Color == nil || item.Metadata.Color.Hex != "#0080FF" {
					t.Fatalf("color meta = %+v, want #0080FF", item.Metadata.Color)
				}
			},
		},
		{
			name:     "rich text edited loses its formatting",
			seedKind: domain.KindRichText,
			seedText: "bolded words",
			seedMeta: domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 12, LineCount: 1, FormatLabel: "HTML"}},
			newText:  "plain words now",
			wantKind: domain.KindText,
			check: func(t *testing.T, item domain.ClipItem) {
				if item.Metadata.RichText != nil {
					t.Fatalf("rich text meta survived: %+v", item.Metadata.RichText)
				}
				for _, rep := range item.Representations {
					if rep.Format == "text/html" {
						t.Fatalf("html representation survived: %+v", rep)
					}
				}
				if len(item.Representations) != 1 || item.Representations[0].Format != "text/plain" {
					t.Fatalf("representations = %+v, want one text/plain", item.Representations)
				}
			},
		},
		{
			name:     "text edited to a url becomes a link",
			seedKind: domain.KindText,
			seedText: "some note",
			newText:  "https://promoted.example.net/x",
			wantKind: domain.KindLink,
			check: func(t *testing.T, item domain.ClipItem) {
				if item.Metadata.Link == nil || item.Metadata.Link.URL != "https://promoted.example.net/x" {
					t.Fatalf("link meta = %+v", item.Metadata.Link)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, store := newUpdateTestService(t)

			reps := []storage.RawRepresentation{{Format: "text/plain", Data: []byte(tc.seedText)}}
			if tc.seedKind == domain.KindRichText {
				reps = append(reps, storage.RawRepresentation{Format: "text/html", Data: []byte("<b>bolded words</b>")})
			}
			id := mustUpsertClip(t, store, storage.UpsertClipInput{
				ContentHash:     domain.HashBytes([]byte(tc.seedText)),
				Kind:            tc.seedKind,
				PlainText:       tc.seedText,
				Metadata:        tc.seedMeta,
				CreatedAtMs:     1000,
				Representations: reps,
			})

			if err := svc.UpdateTextItem(ctx, id, tc.newText); err != nil {
				t.Fatalf("UpdateTextItem: %v", err)
			}

			item, err := store.GetClipItem(ctx, id)
			if err != nil {
				t.Fatalf("GetClipItem: %v", err)
			}
			if item.Kind != tc.wantKind {
				t.Fatalf("Kind = %q, want %q", item.Kind, tc.wantKind)
			}
			if item.PlainText != tc.newText {
				t.Fatalf("PlainText = %q, want %q", item.PlainText, tc.newText)
			}
			if tc.check != nil {
				tc.check(t, item)
			}
		})
	}
}

func TestUpdateTextItemRejectsBlankTextAndMissingItems(t *testing.T) {
	ctx := context.Background()
	svc, store := newUpdateTestService(t)

	id := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash:     domain.HashBytes([]byte("keep me")),
		Kind:            domain.KindText,
		PlainText:       "keep me",
		CreatedAtMs:     1000,
		Representations: []storage.RawRepresentation{{Format: "text/plain", Data: []byte("keep me")}},
	})

	if err := svc.UpdateTextItem(ctx, id, "  \n\t "); !errors.Is(err, ErrEmptyTextItem) {
		t.Fatalf("blank text err = %v, want ErrEmptyTextItem", err)
	}
	item, err := store.GetClipItem(ctx, id)
	if err != nil {
		t.Fatalf("GetClipItem: %v", err)
	}
	if item.PlainText != "keep me" {
		t.Fatalf("PlainText = %q, want it untouched", item.PlainText)
	}

	missing, err := domain.NewClipItemID()
	if err != nil {
		t.Fatalf("NewClipItemID: %v", err)
	}
	if err := svc.UpdateTextItem(ctx, missing, "anything"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("missing item err = %v, want ErrNotFound", err)
	}
}
