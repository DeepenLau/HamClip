package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	InlineThresholdBytes = 32 * 1024
	PreviewMaxRunes      = 500
)

var (
	ErrInvalidClipKind       = errors.New("invalid clip kind")
	ErrInvalidRepresentation = errors.New("invalid representation")
)

type ClipKind string

const (
	KindText     ClipKind = "text"
	KindRichText ClipKind = "rich_text"
	KindLink     ClipKind = "link"
	KindImage    ClipKind = "image"
	KindFile     ClipKind = "file"
	KindColor    ClipKind = "color"
)

func ParseClipKind(raw string) (ClipKind, error) {
	kind := ClipKind(strings.TrimSpace(raw))
	if !kind.Valid() {
		return "", ErrInvalidClipKind
	}
	return kind, nil
}

func (k ClipKind) Valid() bool {
	switch k {
	case KindText, KindRichText, KindLink, KindImage, KindFile, KindColor:
		return true
	default:
		return false
	}
}

// Editable reports whether a clip's content can be replaced by editing its
// text. Images and files are preview only.
func (k ClipKind) Editable() bool {
	switch k {
	case KindText, KindRichText, KindLink, KindColor, KindImage:
		return true
	default:
		return false
	}
}

type TextStats struct {
	Chars int
	Words int
	Lines int
}

func CountTextStats(s string) TextStats {
	return TextStats{
		Chars: utf8.RuneCountInString(s),
		Words: len(strings.Fields(s)),
		Lines: countLines(s),
	}
}

type BlobRefKind string

const (
	BlobRefRep         BlobRefKind = "rep"
	BlobRefThumb       BlobRefKind = "thumb"
	BlobRefLinkPreview BlobRefKind = "link_preview"
	BlobRefFavicon     BlobRefKind = "favicon"
)

func (k BlobRefKind) Valid() bool {
	switch k {
	case BlobRefRep, BlobRefThumb, BlobRefLinkPreview, BlobRefFavicon:
		return true
	default:
		return false
	}
}

type TextMeta struct {
	CharCount int `json:"char_count"`
	LineCount int `json:"line_count"`
}

type RichTextMeta struct {
	CharCount   int    `json:"char_count"`
	LineCount   int    `json:"line_count"`
	FormatLabel string `json:"format_label,omitempty"`
}

type LinkMeta struct {
	URL              string   `json:"url"`
	Host             string   `json:"host,omitempty"`
	PageTitle        string   `json:"page_title,omitempty"`
	FaviconHash      BlobHash `json:"favicon_hash,omitempty"`
	PreviewImageHash BlobHash `json:"preview_image_hash,omitempty"`
}

type ImageMeta struct {
	PixelWidth  int      `json:"pixel_width"`
	PixelHeight int      `json:"pixel_height"`
	ByteSize    int      `json:"byte_size"`
	FormatLabel string   `json:"format_label,omitempty"`
	ThumbHash   BlobHash `json:"thumb_hash,omitempty"`
}

type FileMeta struct {
	Paths       []string `json:"paths"`
	PrimaryName string   `json:"primary_name,omitempty"`
	IsDirectory bool     `json:"is_directory,omitempty"`
	TotalBytes  int64    `json:"total_bytes,omitempty"`
}

type ColorMeta struct {
	Hex   string  `json:"hex"`
	Red   float64 `json:"red"`
	Green float64 `json:"green"`
	Blue  float64 `json:"blue"`
	Alpha float64 `json:"alpha"`
}

type ClipMetadata struct {
	Text     *TextMeta     `json:"text,omitempty"`
	RichText *RichTextMeta `json:"rich_text,omitempty"`
	Link     *LinkMeta     `json:"link,omitempty"`
	Image    *ImageMeta    `json:"image,omitempty"`
	File     *FileMeta     `json:"file,omitempty"`
	Color    *ColorMeta    `json:"color,omitempty"`
}

func (m ClipMetadata) LinkSearchText() string {
	if m.Link == nil {
		return ""
	}
	parts := make([]string, 0, 3)
	for _, s := range []string{m.Link.PageTitle, m.Link.Host, m.Link.URL} {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, " ")
}

func (m ClipMetadata) FileNamesSearchText() string {
	if m.File == nil {
		return ""
	}
	seen := make(map[string]struct{}, len(m.File.Paths)+1)
	parts := make([]string, 0, len(m.File.Paths)+1)
	add := func(name string) {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; ok {
			return
		}
		seen[trimmed] = struct{}{}
		parts = append(parts, trimmed)
	}
	if m.File.PrimaryName != "" {
		add(m.File.PrimaryName)
	}
	for _, p := range m.File.Paths {
		add(pathBaseName(p))
	}
	return strings.Join(parts, " ")
}

func pathBaseName(p string) string {
	trimmed := strings.TrimSpace(p)
	trimmed = strings.TrimRight(trimmed, `/\`)
	if trimmed == "" {
		return ""
	}
	idx := strings.LastIndexAny(trimmed, `/\`)
	if idx < 0 {
		return trimmed
	}
	return trimmed[idx+1:]
}

type RepresentationStorage string

const (
	StorageInline RepresentationStorage = "inline"
	StorageBlob   RepresentationStorage = "blob"
)

type Representation struct {
	Format     string
	Storage    RepresentationStorage
	InlineData []byte
	BlobHash   BlobHash
	ByteSize   int
	SortOrder  int
}

func NewInlineRepresentation(format string, data []byte, sortOrder int) (Representation, error) {
	trimmed := strings.TrimSpace(format)
	if trimmed == "" {
		return Representation{}, ErrInvalidRepresentation
	}
	cloned := make([]byte, len(data))
	copy(cloned, data)
	return Representation{
		Format:     trimmed,
		Storage:    StorageInline,
		InlineData: cloned,
		ByteSize:   len(cloned),
		SortOrder:  sortOrder,
	}, nil
}

func NewBlobRepresentation(format string, hash BlobHash, byteSize int, sortOrder int) (Representation, error) {
	trimmed := strings.TrimSpace(format)
	if trimmed == "" || byteSize < 0 {
		return Representation{}, ErrInvalidRepresentation
	}
	parsedHash, err := ParseBlobHash(string(hash))
	if err != nil {
		return Representation{}, ErrInvalidRepresentation
	}
	return Representation{
		Format:    trimmed,
		Storage:   StorageBlob,
		BlobHash:  parsedHash,
		ByteSize:  byteSize,
		SortOrder: sortOrder,
	}, nil
}

func (r Representation) Validate() error {
	if strings.TrimSpace(r.Format) == "" || r.ByteSize < 0 {
		return ErrInvalidRepresentation
	}
	switch r.Storage {
	case StorageInline:
		if r.BlobHash != "" || r.ByteSize != len(r.InlineData) {
			return ErrInvalidRepresentation
		}
		return nil
	case StorageBlob:
		if len(r.InlineData) != 0 {
			return ErrInvalidRepresentation
		}
		parsed, err := ParseBlobHash(string(r.BlobHash))
		if err != nil || parsed != r.BlobHash {
			return ErrInvalidRepresentation
		}
		return nil
	default:
		return ErrInvalidRepresentation
	}
}

type SourceApp struct {
	AppID       AppID
	DisplayName string
	AppPath     string
	AccentHex   ColorHex
	IconPath    string
	UpdatedAtMs int64
}

type Pinboard struct {
	ID          PinboardID
	Name        string
	ColorHex    ColorHex
	SortOrder   int
	CreatedAtMs int64
	Locked      bool
}

type ClipItem struct {
	ID              ClipItemID
	ContentHash     BlobHash
	Kind            ClipKind
	CustomTitle     string
	PlainText       string
	PreviewText     string
	Metadata        ClipMetadata
	SourceAppID     AppID
	InHistory       bool
	CreatedAtMs     int64
	UpdatedAtMs     int64
	DeletedAtMs     *int64
	Representations []Representation
}

type ClipCardSummary struct {
	ID          ClipItemID
	ContentHash BlobHash
	Kind        ClipKind
	CustomTitle string
	PreviewText string
	Metadata    ClipMetadata
	SourceApp   *SourceApp
	InHistory   bool
	CreatedAtMs int64
	UpdatedAtMs int64
}

func TruncatePreview(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	trimmed := strings.Trim(s, "\r\n")
	if utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	if maxRunes == 1 {
		return "…"
	}
	keep := maxRunes - 1
	count := 0
	for i := range trimmed {
		if count == keep {
			return trimmed[:i] + "…"
		}
		count++
	}
	return trimmed
}
