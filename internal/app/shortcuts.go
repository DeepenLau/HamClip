package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

const (
	maxShortcutClips = 100
	shortcutTimeout  = 20 * time.Second
)

// ShortcutsService does what the actions in the macOS Shortcuts app ask for.
// packaging/macos/shortcuts declares those actions. Locked clips do not
// exist for them.
type ShortcutsService struct {
	store     *storage.Store
	paste     *PasteService
	onChanged func()
}

func NewShortcutsService(store *storage.Store, paste *PasteService, onChanged func()) *ShortcutsService {
	return &ShortcutsService{store: store, paste: paste, onChanged: onChanged}
}

type shortcutRequest struct {
	Action     string              `json:"action"`
	Text       string              `json:"text"`
	Count      int                 `json:"count"`
	Clips      []domain.ClipItemID `json:"clips"`
	Collection domain.PinboardID   `json:"collection"`
}

type shortcutReply struct {
	Clips       []shortcutClip       `json:"clips,omitempty"`
	Collections []shortcutCollection `json:"collections,omitempty"`
	Image       []byte               `json:"image,omitempty"`
	Error       string               `json:"error,omitempty"`
}

type shortcutClip struct {
	ID       domain.ClipItemID `json:"id"`
	Title    string            `json:"title"`
	Text     string            `json:"text"`
	Kind     domain.ClipKind   `json:"kind"`
	App      string            `json:"app"`
	CopiedAt float64           `json:"copiedAt"` // seconds since 1970
}

type shortcutCollection struct {
	ID   domain.PinboardID `json:"id"`
	Name string            `json:"name"`
}

// Handle answers one JSON request.
func (s *ShortcutsService) Handle(ctx context.Context, request []byte) []byte {
	ctx, cancel := context.WithTimeout(ctx, shortcutTimeout)
	defer cancel()
	var req shortcutRequest
	var reply shortcutReply
	err := json.Unmarshal(request, &req)
	if err == nil {
		reply, err = s.do(ctx, req)
	}
	if err != nil {
		reply = shortcutReply{Error: err.Error()}
	}
	out, err := json.Marshal(reply)
	if err != nil {
		return []byte(`{"error":"unreadable answer"}`)
	}
	return out
}

func (s *ShortcutsService) do(ctx context.Context, req shortcutRequest) (shortcutReply, error) {
	limit := min(max(req.Count, 1), maxShortcutClips)
	switch req.Action {
	case "recent":
		return s.find(ctx, domain.SearchQuery{Filters: domain.SearchFilters{OnlyHistory: true, Limit: limit}})
	case "search":
		return s.find(ctx, domain.SearchQuery{RawText: req.Text, Filters: domain.SearchFilters{Limit: limit}})
	case "clips":
		return s.find(ctx, byID(req.Clips))
	case "image":
		return s.image(ctx, req.Clips)
	case "collections":
		pinboards, err := s.store.ListPinboards(ctx)
		var reply shortcutReply
		for _, pb := range pinboards {
			reply.Collections = append(reply.Collections, shortcutCollection{ID: pb.ID, Name: pb.Name})
		}
		return reply, err
	case "create":
		var collection *domain.PinboardID
		if req.Collection != "" {
			collection = &req.Collection
		}
		_, err := s.paste.CreateTextItem(ctx, req.Text, collection)
		s.onChanged()
		return shortcutReply{}, err
	case "add":
		return shortcutReply{}, s.add(ctx, req.Clips, req.Collection)
	default:
		return shortcutReply{}, fmt.Errorf("unknown action %q", req.Action)
	}
}

func byID(ids []domain.ClipItemID) domain.SearchQuery {
	// Without ids the search would find everything.
	return domain.SearchQuery{Filters: domain.SearchFilters{ItemIDs: append([]domain.ClipItemID{}, ids...), Limit: max(len(ids), 1)}}
}

func (s *ShortcutsService) find(ctx context.Context, query domain.SearchQuery) (shortcutReply, error) {
	cards, err := s.store.SearchClips(ctx, query)
	if err != nil {
		return shortcutReply{}, err
	}
	var reply shortcutReply
	for _, card := range cards {
		clip := shortcutClip{ID: card.ID, Title: card.CustomTitle, Kind: card.Kind, CopiedAt: float64(card.UpdatedAtMs) / 1000}
		if card.SourceApp != nil {
			clip.App = card.SourceApp.DisplayName
		}
		if card.Kind == domain.KindImage {
			clip.Text, err = s.store.ImageText(ctx, card.ID)
		} else {
			var item domain.ClipItem
			item, err = s.store.GetClipItem(ctx, card.ID)
			clip.Text = extractItemPlainText(item)
		}
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return shortcutReply{}, err
		}
		reply.Clips = append(reply.Clips, clip)
	}
	return reply, nil
}

// image is the first clip's image as PNG.
func (s *ShortcutsService) image(ctx context.Context, ids []domain.ClipItemID) (shortcutReply, error) {
	cards, err := s.store.SearchClips(ctx, byID(ids))
	if err != nil {
		return shortcutReply{}, err
	}
	if len(cards) == 0 {
		return shortcutReply{}, storage.ErrNotFound
	}
	item, err := s.store.GetClipItem(ctx, cards[0].ID)
	if err != nil {
		return shortcutReply{}, err
	}
	rep, ok := ImageRepresentation(item)
	if !ok {
		return shortcutReply{}, ErrNoImageData
	}
	data, err := s.store.ReadRepresentationData(rep)
	if err != nil || rep.Format == "image/png" {
		return shortcutReply{Image: data}, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return shortcutReply{}, err
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return shortcutReply{Image: buf.Bytes()}, err
}

func (s *ShortcutsService) add(ctx context.Context, ids []domain.ClipItemID, collection domain.PinboardID) error {
	cards, err := s.store.SearchClips(ctx, byID(ids))
	if err != nil {
		return err
	}
	if len(cards) < len(ids) {
		err = storage.ErrNotFound
	}
	for _, card := range cards {
		err = cmp.Or(err, s.store.PinItem(ctx, collection, card.ID, time.Now().UnixMilli()))
	}
	s.onChanged()
	return err
}
