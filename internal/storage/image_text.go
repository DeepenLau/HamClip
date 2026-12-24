package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// NextUnreadImage is the newest image whose text has not been read yet, or
// ErrNotFound.
func (s *Store) NextUnreadImage(ctx context.Context) (domain.ClipItemID, error) {
	var id string
	err := s.reader.QueryRowContext(
		ctx,
		`SELECT id FROM clip_items
		 WHERE kind = 'image' AND image_text IS NULL AND deleted_at IS NULL
		 ORDER BY updated_at DESC
		 LIMIT 1`,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return domain.ClipItemID(id), err
}

// ImageText is the text read from an image, empty if it has none or has not
// been read yet.
func (s *Store) ImageText(ctx context.Context, id domain.ClipItemID) (string, error) {
	var text string
	err := s.reader.QueryRowContext(
		ctx,
		`SELECT COALESCE(image_text, '') FROM clip_items WHERE id = ? AND deleted_at IS NULL`,
		id.String(),
	).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return text, err
}

// SetImageText records the text read from the image with this content, and
// makes the image findable by it. An image that has changed since then is
// left for the next reading.
func (s *Store) SetImageText(ctx context.Context, id domain.ClipItemID, content domain.BlobHash, text string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items SET image_text = ? WHERE id = ? AND kind = 'image' AND content_hash = ?`,
		text, id.String(), content.String(),
	)
	if err != nil {
		return err
	}
	if affected, err := res.RowsAffected(); err != nil || affected == 0 {
		return err
	}
	// Images have no plain text of their own, so theirs takes its place in
	// the index.
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items_fts SET plain_text = ? WHERE item_id = ?`,
		domain.IndexText(text), id.String(),
	); err != nil {
		return err
	}
	return tx.Commit()
}
