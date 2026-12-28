package app

import (
	"bytes"
	"errors"
	"image/png"
	"net/url"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/pkg/clipimport"
	"golang.org/x/image/tiff"
)

// importedClipboard gives the clip of another source the way the system
// clipboard would have given it, so that it is classified and stored alike.
type importedClipboard struct {
	text, html string
	rtf, color []byte
	image      []byte
	files      []string
}

func newImportedClipboard(items []clipimport.Item) importedClipboard {
	var c importedClipboard
	if len(items) == 0 {
		return c
	}
	first := items[0]
	c.text = readImportedText(first)
	c.html = string(importedData(first, "public.html", "text/html"))
	c.rtf = importedData(first, "public.rtf", "text/rtf")
	c.color = importedData(first, domain.AppleColorFormat)
	c.image = readImportedImage(first)
	for _, item := range items {
		if path, ok := importedFilePath(item); ok {
			c.files = append(c.files, path)
		}
	}
	return c
}

func (c importedClipboard) Formats() []string {
	var formats []string
	add := func(present bool, format string) {
		if present {
			formats = append(formats, format)
		}
	}
	add(len(c.files) > 0, "public.file-url")
	add(len(c.image) > 0, "public.png")
	add(c.html != "", "public.html")
	add(len(c.rtf) > 0, "public.rtf")
	add(c.text != "", "public.utf8-plain-text")
	add(len(c.color) > 0, domain.AppleColorFormat)
	return formats
}

func (c importedClipboard) ReadFormat(format string) ([]byte, error) {
	switch format {
	case "public.rtf":
		return c.rtf, nil
	case domain.AppleColorFormat:
		return c.color, nil
	}
	return nil, nil
}

func (c importedClipboard) ReadText() string             { return c.text }
func (c importedClipboard) ReadHTML() string             { return c.html }
func (c importedClipboard) ReadImage() []byte            { return c.image }
func (c importedClipboard) ReadFiles() ([]string, error) { return c.files, nil }

// importedData is the first of the types that the item has.
func importedData(item clipimport.Item, types ...string) []byte {
	for _, t := range types {
		i := slices.IndexFunc(item, func(r clipimport.Representation) bool { return strings.EqualFold(r.Type, t) })
		if i >= 0 && len(item[i].Data) > 0 {
			return item[i].Data
		}
	}
	return nil
}

func readImportedText(item clipimport.Item) string {
	if text := importedData(item, "public.utf8-plain-text", "text/plain", "NSStringPboardType"); len(text) > 0 {
		return string(text)
	}
	if text := importedData(item, "public.utf16-plain-text", "public.utf16-external-plain-text"); len(text) > 1 {
		return decodeUTF16(text)
	}
	return string(importedData(item, "public.url"))
}

// decodeUTF16 reads text in the byte order that its mark gives, or else in
// the one of the Mac.
func decodeUTF16(data []byte) string {
	units := make([]uint16, 0, len(data)/2)
	bigEndian := data[0] == 0xFE && data[1] == 0xFF
	for i := 0; i+1 < len(data); i += 2 {
		lo, hi := data[i], data[i+1]
		if bigEndian {
			lo, hi = hi, lo
		}
		units = append(units, uint16(hi)<<8|uint16(lo))
	}
	return strings.TrimPrefix(string(utf16.Decode(units)), "\uFEFF")
}

// readImportedImage turns a TIFF into a PNG, as reading it from the system
// clipboard does.
func readImportedImage(item clipimport.Item) []byte {
	if data := importedData(item, "public.png", "image/png", "public.jpeg", "image/jpeg"); len(data) > 0 {
		return data
	}
	if data := importedData(item, "public.tiff", "image/tiff"); len(data) > 0 {
		if img, err := tiff.Decode(bytes.NewReader(data)); err == nil {
			var out bytes.Buffer
			if png.Encode(&out, img) == nil {
				return out.Bytes()
			}
		}
	}
	return importedData(item, "com.compuserve.gif", "image/gif", "org.webmproject.webp", "image/webp")
}

func importedFilePath(item clipimport.Item) (string, bool) {
	u, err := url.Parse(string(bytes.TrimRight(importedData(item, "public.file-url"), "\x00")))
	if err != nil || u.Scheme != "file" || u.Path == "" {
		return "", false
	}
	return u.Path, true
}

// errImportIgnored means that the privacy settings keep a clip out.
var errImportIgnored = errors.New("app: clip ignored by the privacy settings")

// importInput makes what is stored from a loaded clip. It writes the images
// the clip refers to, so the caller holds the blobs.
func (r *importRun) importInput(entry clipimport.Entry, clip clipimport.Clip) (storage.ImportClipInput, error) {
	appID := domain.AppID(strings.TrimSpace(clip.App.ID))
	privacy := domain.PrivacyProbe{SourceAppID: appID}
	for _, item := range clip.Items {
		for _, rep := range item {
			privacy.Formats = append(privacy.Formats, rep.Type)
			if strings.EqualFold(rep.Type, domain.CanIncludeInClipboardHistoryFormat) {
				privacy.CanIncludeHistoryData = rep.Data
			}
		}
	}
	if domain.ShouldIgnoreClipboard(privacy, r.rules) {
		return storage.ImportClipInput{}, errImportIgnored
	}

	source := newImportedClipboard(clip.Items)
	probe, reps := readRepresentations(source, source.Formats())
	classified := domain.Classify(probe)
	createdAt, copiedAt := r.importTimes(entry)
	if !classified.Valid || copiedAt <= 0 {
		return storage.ImportClipInput{}, clipimport.ErrUnusable
	}

	in := storage.ImportClipInput{
		SourceKey: entry.Key,
		Clip: storage.UpsertClipInput{
			ContentHash: classified.ContentHash, Kind: classified.Kind, CustomTitle: strings.TrimSpace(clip.Title),
			PlainText: classified.PlainText, Metadata: classified.Metadata, SourceAppID: appID,
			CreatedAtMs: createdAt, Representations: reps,
		},
		UpdatedAtMs: copiedAt,
		Pinboard:    r.boards[entry.BoardKey],
	}
	var err error
	switch meta := &in.Clip.Metadata; classified.Kind {
	case domain.KindImage:
		in.Clip.ExtraBlobRefs, err = attachImageThumb(r.store, meta.Image, probe.ImageBytes)
	case domain.KindFile:
		enrichFileMetadata(meta.File)
	case domain.KindLink:
		meta.Link.PageTitle = strings.TrimSpace(clip.Link.Title)
		meta.Link.FaviconHash, err = r.putLinkImage(clip.Link.Icon)
		if err == nil {
			meta.Link.PreviewImageHash, err = r.putLinkImage(clip.Link.Image)
		}
	}
	if err != nil {
		return storage.ImportClipInput{}, err
	}
	if appID != "" {
		in.App, err = r.sourceApp(appID, clip.App, copiedAt)
	}
	return in, err
}

// importTimes never gives a time to come, which would stay on top of what is
// copied from now on.
func (r *importRun) importTimes(entry clipimport.Entry) (createdAt, copiedAt int64) {
	copiedAt = min(entry.CopiedAt.UnixMilli(), r.startedAt.UnixMilli())
	createdAt = min(entry.CreatedAt.UnixMilli(), copiedAt)
	if createdAt <= 0 {
		createdAt = copiedAt
	}
	return createdAt, copiedAt
}

func (r *importRun) putLinkImage(data []byte) (domain.BlobHash, error) {
	if len(data) == 0 || len(data) > maxLinkAssetBytes || !looksLikeImageAsset(data) {
		return "", nil
	}
	return r.store.Blobs().PutBlob(data)
}

func (r *importRun) sourceApp(id domain.AppID, in clipimport.App, copiedAt int64) (domain.SourceApp, error) {
	if known, ok := r.apps[id]; ok {
		return known, nil
	}
	out := domain.SourceApp{AppID: id, DisplayName: strings.TrimSpace(in.Name), AccentHex: DefaultAccentHex, UpdatedAtMs: copiedAt}
	if out.DisplayName == "" {
		out.DisplayName = id.String()
	}
	if len(in.IconPNG) > 0 {
		path, err := r.store.Blobs().PutAppIcon(id.String(), in.IconPNG)
		if err != nil {
			return domain.SourceApp{}, err
		}
		out.IconPath, out.AccentHex = path, ExtractAccentHex(in.IconPNG)
	}
	r.apps[id] = out
	return out, nil
}
