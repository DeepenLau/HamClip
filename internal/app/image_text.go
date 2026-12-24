package app

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

const (
	// imageTextPause keeps reading a long history from taking over the
	// computer.
	imageTextPause   = 300 * time.Millisecond
	imageTextTimeout = 2 * time.Minute
)

// ErrNoImageText means an image has no text that could be read.
var ErrNoImageText = errors.New("app: no text in image")

// TextRecognizer reads the text in an encoded image. It returns
// platform.ErrUnsupported when this computer cannot read any.
type TextRecognizer func(ctx context.Context, image []byte) (string, error)

// ImageTextService reads the text in stored images, so that search finds
// them by it.
type ImageTextService struct {
	store     *storage.Store
	recognize TextRecognizer
	pause     time.Duration
	wake      chan struct{}
}

func NewImageTextService(store *storage.Store, recognize TextRecognizer) *ImageTextService {
	return &ImageTextService{
		store:     store,
		recognize: recognize,
		pause:     imageTextPause,
		wake:      make(chan struct{}, 1),
	}
}

// Wake tells Run that there may be new images.
func (s *ImageTextService) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run reads every image not read yet, newest first, then waits for more. It
// returns when ctx ends or this computer cannot read text.
func (s *ImageTextService) Run(ctx context.Context) {
	for ctx.Err() == nil {
		id, err := s.store.NextUnreadImage(ctx)
		if err != nil {
			if !errors.Is(err, storage.ErrNotFound) && ctx.Err() == nil {
				log.Printf("openpaste: look for unread images: %v", err)
			}
			select {
			case <-ctx.Done():
			case <-s.wake:
			}
			continue
		}
		_, err = s.read(ctx, id)
		if errors.Is(err, platform.ErrUnsupported) {
			log.Printf("openpaste: images cannot be found by their text: %v", err)
			return
		}
		if err != nil && !errors.Is(err, storage.ErrNotFound) && ctx.Err() == nil {
			log.Printf("openpaste: read image text: %v", err)
		}
		_ = sleep(ctx, s.pause)
	}
}

// Extract is the text in an image. An image in which none was found is read
// once more.
func (s *ImageTextService) Extract(ctx context.Context, id domain.ClipItemID) (string, error) {
	text, err := s.store.ImageText(ctx, id)
	if err == nil && text == "" {
		text, err = s.read(ctx, id)
	}
	if err == nil && text == "" {
		err = ErrNoImageText
	}
	return text, err
}

func (s *ImageTextService) read(ctx context.Context, id domain.ClipItemID) (string, error) {
	item, err := s.store.GetClipItem(ctx, id)
	if err != nil {
		return "", err
	}
	text, err := s.recognizeItem(ctx, item)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if errors.Is(err, platform.ErrUnsupported) {
		return "", err
	}
	if err != nil {
		// Recorded as having no text, or it would be tried for ever.
		log.Printf("openpaste: no text read from image %s: %v", id, err)
	}
	return text, s.store.SetImageText(ctx, id, item.ContentHash, text)
}

func (s *ImageTextService) recognizeItem(ctx context.Context, item domain.ClipItem) (string, error) {
	rep, ok := ImageRepresentation(item)
	if !ok {
		return "", ErrNoImageData
	}
	data, err := s.store.ReadRepresentationData(rep)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, imageTextTimeout)
	defer cancel()
	text, err := s.recognize(ctx, data)
	return strings.TrimSpace(text), err
}
