package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
)

var ErrNoImageData = errors.New("app: item has no image data")

func attachImageThumb(store *storage.Store, meta *domain.ImageMeta, imageBytes []byte) ([]storage.BlobRefEntry, error) {
	jpg, w, h, label, ok := GenerateThumbnailJPEG(imageBytes, DefaultThumbMaxSide)
	if !ok {
		return nil, nil
	}
	thumbHash := domain.HashBytes(jpg)
	if err := store.Blobs().PutThumb(thumbHash, jpg); err != nil {
		return nil, err
	}
	meta.ThumbHash = thumbHash
	if meta.PixelWidth == 0 && w > 0 {
		meta.PixelWidth = w
		meta.PixelHeight = h
	}
	if (meta.FormatLabel == "" || meta.FormatLabel == "IMAGE") && label != "" {
		meta.FormatLabel = label
	}
	return []storage.BlobRefEntry{{Hash: thumbHash, Kind: domain.BlobRefThumb}}, nil
}

// ImageRepresentation is the item's stored image, not its thumbnail.
func ImageRepresentation(item domain.ClipItem) (domain.Representation, bool) {
	for _, rep := range item.Representations {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rep.Format)), "image/") {
			return rep, true
		}
	}
	return domain.Representation{}, false
}

// RotateImageItem turns an image clockwise by quarter turns and stores the
// result as PNG in place of the original.
func (s *PasteService) RotateImageItem(ctx context.Context, id domain.ClipItemID, quarterTurns int) error {
	turns := (quarterTurns%4 + 4) % 4
	if turns == 0 {
		return nil
	}
	item, err := s.store.GetClipItem(ctx, id)
	if err != nil {
		return err
	}
	rep, ok := ImageRepresentation(item)
	if item.Kind != domain.KindImage || !ok {
		return ErrNoImageData
	}
	data, err := s.store.ReadRepresentationData(rep)
	if err != nil {
		return err
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("app: decode image to rotate: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, rotateQuarterTurns(src, turns)); err != nil {
		return err
	}

	classified := domain.Classify(domain.ClipboardProbe{ImageBytes: buf.Bytes(), ImageFormat: "image/png"})
	if !classified.Valid || classified.Metadata.Image == nil {
		return ErrNoImageData
	}
	defer s.store.Blobs().Hold()()
	refs, err := attachImageThumb(s.store, classified.Metadata.Image, buf.Bytes())
	if err != nil {
		return err
	}
	return s.store.ReplaceClipItemContent(ctx, id, storage.ReplaceClipContentInput{
		ContentHash:     classified.ContentHash,
		Kind:            classified.Kind,
		PlainText:       item.PlainText,
		Metadata:        classified.Metadata,
		Representations: []storage.RawRepresentation{{Format: "image/png", Data: buf.Bytes()}},
		ExtraBlobRefs:   refs,
	})
}

func rotateQuarterTurns(src image.Image, turns int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	in := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(in, in.Bounds(), src, b.Min, draw.Src)

	outW, outH := w, h
	if turns%2 == 1 {
		outW, outH = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch turns {
			case 1:
				dx, dy = h-1-y, x
			case 2:
				dx, dy = w-1-x, h-1-y
			case 3:
				dx, dy = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(dx, dy):][:4], in.Pix[in.PixOffset(x, y):][:4])
		}
	}
	return out
}
