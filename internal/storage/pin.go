package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// lockedItems selects the clips in locked pinboards. Such a clip is never in
// an unlocked pinboard as well: whatever would put it in both copies it.
const lockedItems = `SELECT lpi.item_id FROM pinboard_items lpi
	JOIN pinboards lp ON lp.id = lpi.pinboard_id WHERE lp.is_locked = 1`

// PinItem puts a clip in a pinboard. Where only one of the two is locked, it
// puts a copy there and leaves the clip where it is.
func (s *Store) PinItem(ctx context.Context, pinboardID domain.PinboardID, itemID domain.ClipItemID, pinnedAtMs int64) error {
	return s.pinItem(ctx, pinboardID, itemID, pinnedAtMs, false)
}

// MoveItem puts a clip in a pinboard. If that one is locked, the clip leaves
// the history and every pinboard that is not.
func (s *Store) MoveItem(ctx context.Context, pinboardID domain.PinboardID, itemID domain.ClipItemID, pinnedAtMs int64) error {
	return s.pinItem(ctx, pinboardID, itemID, pinnedAtMs, true)
}

func (s *Store) pinItem(ctx context.Context, pinboardID domain.PinboardID, itemID domain.ClipItemID, pinnedAtMs int64, move bool) error {
	parsedPinboardID, err := domain.ParsePinboardID(string(pinboardID))
	if err != nil {
		return ErrInvalidInput
	}
	parsedItemID, err := domain.ParseClipItemID(string(itemID))
	if err != nil {
		return ErrInvalidInput
	}
	if pinnedAtMs <= 0 {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var pinboardLocked, itemLocked, pinned bool
	err = tx.QueryRowContext(
		ctx,
		`SELECT p.is_locked,
		        c.id IN (`+lockedItems+`),
		        EXISTS (
					SELECT 1 FROM pinboard_items pi JOIN clip_items pc ON pc.id = pi.item_id
					WHERE pi.pinboard_id = p.id AND pc.content_hash = c.content_hash AND pc.deleted_at IS NULL
					  AND (pc.id = c.id OR p.is_locked <> (c.id IN (`+lockedItems+`)))
				)
		 FROM pinboards p, clip_items c
		 WHERE p.id = ? AND c.id = ? AND c.deleted_at IS NULL`,
		parsedPinboardID.String(), parsedItemID.String(),
	).Scan(&pinboardLocked, &itemLocked, &pinned)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	moving := move && pinboardLocked && !itemLocked
	if pinned && !moving {
		return nil
	}
	switch {
	case moving:
		if _, err := tx.ExecContext(ctx, `DELETE FROM pinboard_items WHERE item_id = ?`, parsedItemID.String()); err != nil {
			return err
		}
	case pinboardLocked != itemLocked:
		parsedItemID, err = copyClip(ctx, tx, parsedItemID)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO pinboard_items (pinboard_id, item_id, position, pinned_at)
		 SELECT ?, ?, COALESCE(MAX(position), -1) + 1, ? FROM pinboard_items WHERE pinboard_id = ?`,
		parsedPinboardID.String(), parsedItemID.String(), pinnedAtMs, parsedPinboardID.String(),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// copyClip makes a second clip with the same content and times, which is not
// in the history.
func copyClip(ctx context.Context, tx *sql.Tx, id domain.ClipItemID) (domain.ClipItemID, error) {
	copied, err := domain.NewClipItemID()
	if err != nil {
		return "", err
	}
	for _, stmt := range []string{
		`INSERT INTO clip_items (
			id, content_hash, kind, custom_title, plain_text, preview_text, metadata_json,
			source_app_id, in_history, created_at, updated_at, deleted_at, image_text
		 ) SELECT ?, content_hash, kind, custom_title, plain_text, preview_text, metadata_json,
			source_app_id, 0, created_at, updated_at, deleted_at, image_text
		 FROM clip_items WHERE id = ?`,
		`INSERT INTO clip_representations (item_id, format, inline_data, blob_hash, byte_size, sort_order)
		 SELECT ?, format, inline_data, blob_hash, byte_size, sort_order
		 FROM clip_representations WHERE item_id = ?`,
		`INSERT INTO blob_refs (item_id, blob_hash, kind)
		 SELECT ?, blob_hash, kind FROM blob_refs WHERE item_id = ?`,
		`INSERT INTO clip_items_fts (item_id, custom_title, plain_text, link_meta, file_names, source_app_name)
		 SELECT ?, custom_title, plain_text, link_meta, file_names, source_app_name
		 FROM clip_items_fts WHERE item_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, copied.String(), id.String()); err != nil {
			return "", err
		}
	}
	return copied, nil
}

// SetPinboardLocked locks a pinboard, which takes its clips out of the
// history and every search, or removes the lock, which gives them back to
// where their own times put them. A clip that is also in a pinboard of the
// other kind stays as it is there.
func (s *Store) SetPinboardLocked(ctx context.Context, id domain.PinboardID, locked bool) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `UPDATE pinboards SET is_locked = ? WHERE id = ?`, locked, id.String())
	if err != nil {
		return err
	}
	if affected, err := res.RowsAffected(); err != nil {
		return err
	} else if affected == 0 {
		return ErrNotFound
	}
	shared, err := sharedAcrossLocks(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, itemID := range shared {
		copied, err := copyClip(ctx, tx, itemID)
		if err != nil {
			return err
		}
		// The place in the history goes with this pinboard's copy.
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE clip_items SET in_history = (id = ?) WHERE id IN (?, ?) AND EXISTS (
				SELECT 1 FROM clip_items WHERE id = ? AND in_history = 1
			 )`,
			copied.String(), copied.String(), itemID.String(), itemID.String(),
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE pinboard_items SET item_id = ? WHERE pinboard_id = ? AND item_id = ?`,
			copied.String(), id.String(), itemID.String(),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// sharedAcrossLocks lists the pinboard's clips that are also in a pinboard
// that is locked when this one is not, or the other way round.
func sharedAcrossLocks(ctx context.Context, tx *sql.Tx, id domain.PinboardID) ([]domain.ClipItemID, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT DISTINCT mine.item_id
		 FROM pinboard_items mine
		 JOIN pinboards p ON p.id = mine.pinboard_id
		 JOIN pinboard_items other ON other.item_id = mine.item_id
		 JOIN pinboards op ON op.id = other.pinboard_id
		 WHERE p.id = ? AND op.is_locked <> p.is_locked`,
		id.String(),
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var shared []domain.ClipItemID
	for rows.Next() {
		var itemID string
		if err := rows.Scan(&itemID); err != nil {
			return nil, err
		}
		shared = append(shared, domain.ClipItemID(itemID))
	}
	return shared, rows.Err()
}
