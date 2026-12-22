package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipKind(t *testing.T) {
	validKinds := []ClipKind{
		KindText,
		KindRichText,
		KindLink,
		KindImage,
		KindFile,
		KindColor,
	}
	for _, kind := range validKinds {
		if !kind.Valid() {
			t.Fatalf("ClipKind(%q).Valid() = false, want true", kind)
		}
		parsed, err := ParseClipKind(" " + string(kind) + " ")
		if err != nil {
			t.Fatalf("ParseClipKind(%q) error = %v", kind, err)
		}
		if parsed != kind {
			t.Fatalf("ParseClipKind(%q) = %q, want %q", kind, parsed, kind)
		}
	}

	for _, raw := range []string{"", "TEXT", "unknown", "audio"} {
		if ClipKind(raw).Valid() {
			t.Fatalf("ClipKind(%q).Valid() = true, want false", raw)
		}
		if _, err := ParseClipKind(raw); !errors.Is(err, ErrInvalidClipKind) {
			t.Fatalf("ParseClipKind(%q) error = %v, want ErrInvalidClipKind", raw, err)
		}
	}
}

func TestBlobRefKind(t *testing.T) {
	for _, k := range []BlobRefKind{BlobRefRep, BlobRefThumb, BlobRefLinkPreview, BlobRefFavicon} {
		if !k.Valid() {
			t.Fatalf("BlobRefKind(%q).Valid() = false, want true", k)
		}
	}
	if BlobRefKind("other").Valid() {
		t.Fatalf("BlobRefKind(other).Valid() = true, want false")
	}
}

func TestClipMetadataJSONAndSearchHelpers(t *testing.T) {
	thumbHash := HashBytes([]byte("thumb"))
	faviconHash := HashBytes([]byte("favicon"))
	previewHash := HashBytes([]byte("preview"))

	meta := ClipMetadata{
		Text:     &TextMeta{CharCount: 12, LineCount: 2},
		RichText: &RichTextMeta{CharCount: 20, LineCount: 3, FormatLabel: "HTML"},
		Link: &LinkMeta{
			URL:              "https://github.com/egoist/mygo",
			Host:             "github.com",
			PageTitle:        "MyGo Framework",
			FaviconHash:      faviconHash,
			PreviewImageHash: previewHash,
		},
		Image: &ImageMeta{
			PixelWidth:  1920,
			PixelHeight: 1080,
			ByteSize:    204800,
			FormatLabel: "PNG",
			ThumbHash:   thumbHash,
		},
		File: &FileMeta{
			Paths: []string{
				"/Users/someone/Docs/roadmap.pdf",
				`C:\Users\someone\Notes\spec.md`,
				"/Users/someone/Workspace/OpenPaste/",
				"/",
			},
			PrimaryName: "roadmap.pdf",
			IsDirectory: false,
			TotalBytes:  4096,
		},
		Color: &ColorMeta{
			Hex:   "#1F6FEB",
			Red:   0.12,
			Green: 0.43,
			Blue:  0.92,
			Alpha: 1,
		},
	}

	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("json.Marshal(meta) error = %v", err)
	}
	var decoded ClipMetadata
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(meta) error = %v", err)
	}
	if decoded.Link == nil || decoded.Link.PageTitle != "MyGo Framework" || decoded.Link.FaviconHash != faviconHash {
		t.Fatalf("decoded Link = %+v", decoded.Link)
	}
	if decoded.Image == nil || decoded.Image.ThumbHash != thumbHash || decoded.Image.PixelWidth != 1920 {
		t.Fatalf("decoded Image = %+v", decoded.Image)
	}
	if decoded.File == nil || len(decoded.File.Paths) != 4 || decoded.File.PrimaryName != "roadmap.pdf" {
		t.Fatalf("decoded File = %+v", decoded.File)
	}
	if decoded.Color == nil || decoded.Color.Hex != "#1F6FEB" || decoded.Color.Alpha != 1 {
		t.Fatalf("decoded Color = %+v", decoded.Color)
	}

	if got, want := meta.LinkSearchText(), "MyGo Framework github.com https://github.com/egoist/mygo"; got != want {
		t.Fatalf("LinkSearchText() = %q, want %q", got, want)
	}
	if got, want := meta.FileNamesSearchText(), "roadmap.pdf spec.md OpenPaste"; got != want {
		t.Fatalf("FileNamesSearchText() = %q, want %q", got, want)
	}

	empty := ClipMetadata{}
	if got := empty.LinkSearchText(); got != "" {
		t.Fatalf("empty LinkSearchText() = %q, want empty", got)
	}
	if got := empty.FileNamesSearchText(); got != "" {
		t.Fatalf("empty FileNamesSearchText() = %q, want empty", got)
	}
}

func TestRepresentation(t *testing.T) {
	t.Run("inline constructor clones payload and allows empty slice", func(t *testing.T) {
		src := []byte("hello")
		rep, err := NewInlineRepresentation(" text/plain ", src, 1)
		if err != nil {
			t.Fatalf("NewInlineRepresentation error = %v", err)
		}
		src[0] = 'X'
		if rep.Format != "text/plain" || rep.Storage != StorageInline || !bytes.Equal(rep.InlineData, []byte("hello")) || rep.ByteSize != 5 || rep.SortOrder != 1 {
			t.Fatalf("unexpected inline rep = %+v", rep)
		}
		if err := rep.Validate(); err != nil {
			t.Fatalf("Validate() error = %v", err)
		}

		emptyRep, err := NewInlineRepresentation("text/plain", nil, 0)
		if err != nil {
			t.Fatalf("NewInlineRepresentation(nil) error = %v", err)
		}
		if emptyRep.Storage != StorageInline || len(emptyRep.InlineData) != 0 || emptyRep.ByteSize != 0 {
			t.Fatalf("expected empty inline representation, got %+v", emptyRep)
		}
		if err := emptyRep.Validate(); err != nil {
			t.Fatalf("empty inline Validate() error = %v", err)
		}
	})

	t.Run("blob constructor normalizes hash and validates", func(t *testing.T) {
		h := HashBytes([]byte("large image"))
		rep, err := NewBlobRepresentation(" image/png ", BlobHash(strings.ToUpper(h.String())), 65536, 2)
		if err != nil {
			t.Fatalf("NewBlobRepresentation error = %v", err)
		}
		if rep.Format != "image/png" || rep.Storage != StorageBlob || rep.BlobHash != h || len(rep.InlineData) != 0 || rep.ByteSize != 65536 || rep.SortOrder != 2 {
			t.Fatalf("unexpected blob rep = %+v", rep)
		}
		if err := rep.Validate(); err != nil {
			t.Fatalf("Validate() error = %v", err)
		}
	})

	t.Run("constructors reject invalid inputs", func(t *testing.T) {
		h := HashBytes([]byte("payload"))
		if _, err := NewInlineRepresentation("   ", []byte("a"), 0); !errors.Is(err, ErrInvalidRepresentation) {
			t.Fatalf("empty inline format error = %v, want ErrInvalidRepresentation", err)
		}
		if _, err := NewBlobRepresentation("", h, 10, 0); !errors.Is(err, ErrInvalidRepresentation) {
			t.Fatalf("empty blob format error = %v, want ErrInvalidRepresentation", err)
		}
		if _, err := NewBlobRepresentation("image/png", BlobHash("bad"), 10, 0); !errors.Is(err, ErrInvalidRepresentation) {
			t.Fatalf("bad blob hash error = %v, want ErrInvalidRepresentation", err)
		}
		if _, err := NewBlobRepresentation("image/png", h, -1, 0); !errors.Is(err, ErrInvalidRepresentation) {
			t.Fatalf("negative byteSize error = %v, want ErrInvalidRepresentation", err)
		}
	})

	t.Run("validate enforces format, storage discriminator, canonical hash, and byte size", func(t *testing.T) {
		h := HashBytes([]byte("payload"))
		invalid := []struct {
			name string
			rep  Representation
		}{
			{
				name: "empty format",
				rep:  Representation{Format: " ", Storage: StorageInline, InlineData: []byte("a"), ByteSize: 1},
			},
			{
				name: "missing storage discriminator",
				rep:  Representation{Format: "text/plain", InlineData: []byte("a"), ByteSize: 1},
			},
			{
				name: "inline storage with blob hash",
				rep:  Representation{Format: "text/plain", Storage: StorageInline, InlineData: []byte("a"), BlobHash: h, ByteSize: 1},
			},
			{
				name: "blob storage with inline payload",
				rep:  Representation{Format: "text/plain", Storage: StorageBlob, InlineData: []byte("a"), BlobHash: h, ByteSize: 1},
			},
			{
				name: "inline byte size mismatch",
				rep:  Representation{Format: "text/plain", Storage: StorageInline, InlineData: []byte("abc"), ByteSize: 2},
			},
			{
				name: "negative byte size on blob",
				rep:  Representation{Format: "image/png", Storage: StorageBlob, BlobHash: h, ByteSize: -5},
			},
			{
				name: "non-canonical uppercase blob hash",
				rep:  Representation{Format: "image/png", Storage: StorageBlob, BlobHash: BlobHash(strings.ToUpper(h.String())), ByteSize: 10},
			},
			{
				name: "malformed blob hash",
				rep:  Representation{Format: "image/png", Storage: StorageBlob, BlobHash: BlobHash("not-a-hash"), ByteSize: 10},
			},
		}
		for _, tt := range invalid {
			t.Run(tt.name, func(t *testing.T) {
				if err := tt.rep.Validate(); !errors.Is(err, ErrInvalidRepresentation) {
					t.Fatalf("Validate() = %v, want ErrInvalidRepresentation", err)
				}
			})
		}
	})
}

func TestTruncatePreview(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxRunes int
		want     string
	}{
		{
			name:     "non-positive limit returns empty",
			input:    "hello",
			maxRunes: 0,
			want:     "",
		},
		{
			name:     "short string trims outer newlines only",
			input:    "\r\n  indented line\nsecond line\r\n",
			maxRunes: 50,
			want:     "  indented line\nsecond line",
		},
		{
			name:     "exact rune limit does not truncate",
			input:    "剪贴板管理",
			maxRunes: 5,
			want:     "剪贴板管理",
		},
		{
			name:     "multibyte CJK and emoji truncate cleanly on rune boundary",
			input:    "剪贴板管理器🚀测试",
			maxRunes: 6,
			want:     "剪贴板管理…",
		},
		{
			name:     "limit of 1 returns ellipsis when truncated",
			input:    "ab",
			maxRunes: 1,
			want:     "…",
		},
		{
			name:     "limit of 1 keeps single rune when not truncated",
			input:    "剪",
			maxRunes: 1,
			want:     "剪",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TruncatePreview(tt.input, tt.maxRunes)
			if got != tt.want {
				t.Fatalf("TruncatePreview(%q, %d) = %q, want %q", tt.input, tt.maxRunes, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("TruncatePreview produced invalid UTF-8: %q", got)
			}
			if tt.maxRunes > 0 && utf8.RuneCountInString(got) > tt.maxRunes {
				t.Fatalf("rune count %d exceeds maxRunes %d", utf8.RuneCountInString(got), tt.maxRunes)
			}
		})
	}
}
