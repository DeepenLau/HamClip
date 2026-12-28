package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DeepenLau/HamClip/internal/domain"
)

// ImportBatch is one import from another source. Until it is finished, the
// next launch takes it back.
type ImportBatch struct {
	ID           string
	Source       string
	StartedAtMs  int64
	FinishedAtMs int64
	// PrevRetention is how long the history was kept before the batch changed
	// that, or empty if it did not.
	PrevRetention string
}

type ImportPinboard struct {
	Key      string
	Name     string
	ColorHex domain.ColorHex
}

// ImportClipInput is a clip from another source. Clip.CreatedAtMs is when it
// was first copied, UpdatedAtMs when it was copied last.
type ImportClipInput struct {
	SourceKey   string
	Clip        UpsertClipInput
	UpdatedAtMs int64
	// App describes Clip.SourceAppID. An app already known stays as it is.
	App domain.SourceApp
	// Pinboard is nil for a clip of the history.
	Pinboard *ImportPinboard
}

type ImportCounts struct {
	Created int
	// Merged counts the entries whose content was there already.
	Merged int
}

func (s *Store) BeginImport(ctx context.Context, source string, startedAtMs int64, prevRetention string) (ImportBatch, error) {
	id, err := domain.NewClipItemID()
	if err != nil {
		return ImportBatch{}, err
	}
	batch := ImportBatch{ID: id.String(), Source: source, StartedAtMs: startedAtMs, PrevRetention: prevRetention}
	_, err = s.writer.ExecContext(ctx,
		`INSERT INTO import_batches (id, source, started_at, prev_retention) VALUES (?, ?, ?, ?)`,
		batch.ID, source, startedAtMs, prevRetention)
	return batch, err
}

// FinishImport settles a batch. One that changed nothing is forgotten, which
// leaves the batch before it as the one that can be undone.
func (s *Store) FinishImport(ctx context.Context, batch ImportBatch, finishedAtMs int64) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE import_batches SET finished_at = ? WHERE id = ?`, finishedAtMs, batch.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM import_batches WHERE id = ? AND NOT EXISTS (SELECT 1 FROM import_entries WHERE batch_id = ?)`,
		batch.ID, batch.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// LastImport is the newest finished batch, or ErrNotFound.
func (s *Store) LastImport(ctx context.Context) (ImportBatch, error) {
	var b ImportBatch
	err := s.reader.QueryRowContext(ctx,
		`SELECT id, source, started_at, finished_at FROM import_batches
		 WHERE finished_at IS NOT NULL ORDER BY started_at DESC, rowid DESC LIMIT 1`,
	).Scan(&b.ID, &b.Source, &b.StartedAtMs, &b.FinishedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return ImportBatch{}, ErrNotFound
	}
	return b, err
}

// ImportedKeys has the entries of a source whose clips are still here.
func (s *Store) ImportedKeys(ctx context.Context, source string) (map[string]struct{}, error) {
	keys, err := queryStrings(ctx, s.reader,
		`SELECT e.source_key FROM import_entries e JOIN clip_items c ON c.id = e.item_id
		 WHERE e.source = ? AND c.deleted_at IS NULL`, source)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		out[key] = struct{}{}
	}
	return out, nil
}

// ImportClips adds clips to a batch, all of them or none. The caller holds
// the blobs that the clips refer to.
//
// Content that is already here is not added again. An entry of the history
// moves the clip it matches to the later of the two times. An entry of a
// pinboard only pins it.
func (s *Store) ImportClips(ctx context.Context, batch ImportBatch, clips []ImportClipInput) (ImportCounts, error) {
	defer s.blobs.Hold()()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return ImportCounts{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var counts ImportCounts
	for _, clip := range clips {
		created, err := s.importClip(ctx, tx, batch, clip)
		if err != nil {
			return ImportCounts{}, err
		}
		if created {
			counts.Created++
		} else {
			counts.Merged++
		}
	}
	return counts, tx.Commit()
}

func (s *Store) importClip(ctx context.Context, tx *sql.Tx, batch ImportBatch, in ImportClipInput) (created bool, err error) {
	hash, appID, extraRefs, err := parseClipInput(in.Clip)
	if err != nil {
		return false, err
	}
	if in.SourceKey == "" || in.UpdatedAtMs < in.Clip.CreatedAtMs {
		return false, ErrInvalidInput
	}
	if appID != "" {
		if err := addSourceApp(ctx, tx, appID, in.App); err != nil {
			return false, err
		}
	}

	var boardID domain.PinboardID
	var boardLocked bool
	if in.Pinboard != nil {
		boardID, boardLocked, err = importPinboard(ctx, tx, batch, *in.Pinboard)
		if err != nil {
			return false, err
		}
	}

	itemID, found, err := findImportTarget(ctx, tx, hash, boardID, boardLocked)
	if err != nil {
		return false, err
	}
	if found {
		err = mergeImport(ctx, tx, batch, itemID, in)
	} else {
		itemID, err = s.insertClip(ctx, tx, in.Clip, hash, appID, extraRefs, in.UpdatedAtMs, in.Pinboard == nil)
		if err == nil {
			_, err = tx.ExecContext(ctx,
				`INSERT INTO import_changes (batch_id, item_id, created, title_added, updated_at, content_hash, title_hash)
				 VALUES (?, ?, 1, 0, ?, ?, ?)`,
				batch.ID, itemID.String(), in.UpdatedAtMs, hash.String(), titleHash(in.Clip.CustomTitle))
		}
	}
	if err != nil {
		return false, err
	}

	if boardID != "" {
		if err := importPin(ctx, tx, batch, boardID, itemID, in.UpdatedAtMs); err != nil {
			return false, err
		}
	}
	_, err = tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO import_entries (source, source_key, item_id, batch_id) VALUES (?, ?, ?, ?)`,
		batch.Source, in.SourceKey, itemID.String(), batch.ID)
	return !found, err
}

// findImportTarget looks for a clip with the same content. For a locked
// pinboard only its own clips count, and for anything else no locked clip
// does.
func findImportTarget(ctx context.Context, tx *sql.Tx, hash domain.BlobHash, boardID domain.PinboardID, boardLocked bool) (domain.ClipItemID, bool, error) {
	query := `SELECT id FROM clip_items
		 WHERE content_hash = ? AND deleted_at IS NULL AND id NOT IN (` + lockedItems + `)
		 ORDER BY updated_at DESC LIMIT 1`
	args := []any{hash.String()}
	if boardLocked {
		query = `SELECT c.id FROM clip_items c JOIN pinboard_items pi ON pi.item_id = c.id
			 WHERE c.content_hash = ? AND c.deleted_at IS NULL AND pi.pinboard_id = ? LIMIT 1`
		args = append(args, boardID.String())
	}
	var id string
	err := tx.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return domain.ClipItemID(id), err == nil, err
}

func mergeImport(ctx context.Context, tx *sql.Tx, batch ImportBatch, id domain.ClipItemID, in ImportClipInput) error {
	var title, hash string
	var createdAt, updatedAt int64
	var inHistory bool
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(custom_title, ''), content_hash, created_at, updated_at, in_history FROM clip_items WHERE id = ?`,
		id.String()).Scan(&title, &hash, &createdAt, &updatedAt, &inHistory); err != nil {
		return err
	}

	newCreated, newUpdated, newInHistory := createdAt, updatedAt, inHistory
	if in.Pinboard == nil {
		newCreated = min(createdAt, in.Clip.CreatedAtMs)
		newUpdated = max(updatedAt, in.UpdatedAtMs)
		newInHistory = true
	}
	titleAdded := title == "" && in.Clip.CustomTitle != ""
	if titleAdded {
		title = in.Clip.CustomTitle
		if _, err := tx.ExecContext(ctx, `UPDATE clip_items_fts SET custom_title = ? WHERE item_id = ?`,
			domain.IndexText(title), id.String()); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE clip_items SET custom_title = ?, created_at = ?, updated_at = ?, in_history = ? WHERE id = ?`,
		nullString(title), newCreated, newUpdated, newInHistory, id.String()); err != nil {
		return err
	}
	// A second entry with the same content only moves on what the batch itself
	// left. What the user changed in between must still show as changed.
	_, err := tx.ExecContext(ctx,
		`INSERT INTO import_changes (
			batch_id, item_id, created, title_added, updated_at, content_hash, title_hash,
			prev_created_at, prev_updated_at, prev_in_history
		 ) VALUES (?, ?, 0, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (batch_id, item_id) DO UPDATE SET
			updated_at = CASE WHEN updated_at = excluded.prev_updated_at THEN excluded.updated_at ELSE updated_at END,
			title_hash = CASE WHEN excluded.title_added THEN excluded.title_hash ELSE title_hash END,
			title_added = MAX(title_added, excluded.title_added)`,
		batch.ID, id.String(), titleAdded, newUpdated, hash, titleHash(title), createdAt, updatedAt, inHistory)
	return err
}

// importPinboard finds the pinboard that a source's one became, or makes it.
func importPinboard(ctx context.Context, tx *sql.Tx, batch ImportBatch, in ImportPinboard) (domain.PinboardID, bool, error) {
	var id string
	var locked bool
	err := tx.QueryRowContext(ctx,
		`SELECT p.id, p.is_locked FROM import_pinboards ip JOIN pinboards p ON p.id = ip.pinboard_id
		 WHERE ip.source = ? AND ip.source_key = ?`, batch.Source, in.Key).Scan(&id, &locked)
	if err == nil {
		return domain.PinboardID(id), locked, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}

	color, err := domain.ParseColorHex(string(in.ColorHex))
	if err != nil || in.Key == "" || strings.TrimSpace(in.Name) == "" {
		return "", false, ErrInvalidInput
	}
	names, err := queryStrings(ctx, tx, `SELECT name FROM pinboards`)
	if err != nil {
		return "", false, err
	}
	newID, err := domain.NewPinboardID()
	if err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO pinboards (id, name, color_hex, sort_order, created_at)
		 SELECT ?, ?, ?, COALESCE(MAX(sort_order), -1) + 1, ? FROM pinboards`,
		newID.String(), freeName(strings.TrimSpace(in.Name), names), color.String(), batch.StartedAtMs); err != nil {
		return "", false, err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO import_pinboards (source, source_key, pinboard_id, batch_id) VALUES (?, ?, ?, ?)`,
		batch.Source, in.Key, newID.String(), batch.ID)
	return newID, false, err
}

// freeName is name, with a number after it if it is taken.
func freeName(name string, taken []string) string {
	used := make(map[string]bool, len(taken))
	for _, t := range taken {
		used[t] = true
	}
	free := name
	for n := 2; used[free]; n++ {
		free = fmt.Sprintf("%s %d", name, n)
	}
	return free
}

func importPin(ctx context.Context, tx *sql.Tx, batch ImportBatch, boardID domain.PinboardID, itemID domain.ClipItemID, pinnedAtMs int64) error {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO pinboard_items (pinboard_id, item_id, position, pinned_at)
		 SELECT ?, ?, COALESCE(MAX(position), -1) + 1, ? FROM pinboard_items WHERE pinboard_id = ?
		 ON CONFLICT DO NOTHING`,
		boardID.String(), itemID.String(), pinnedAtMs, boardID.String())
	if err != nil {
		return err
	}
	if added, err := res.RowsAffected(); err != nil || added == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO import_pins (batch_id, item_id, pinboard_id) VALUES (?, ?, ?)`,
		batch.ID, itemID.String(), boardID.String())
	return err
}

func addSourceApp(ctx context.Context, tx *sql.Tx, id domain.AppID, app domain.SourceApp) error {
	accent, err := domain.ParseColorHex(string(app.AccentHex))
	name := strings.TrimSpace(app.DisplayName)
	if err != nil || name == "" {
		return ErrInvalidInput
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO source_apps (app_id, display_name, app_path, accent_hex, icon_path, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		id.String(), name, app.AppPath, accent.String(), app.IconPath, app.UpdatedAtMs)
	return err
}

// UnfinishedImports lists the batches that never finished, newest first, which
// is the order to take them back in.
func (s *Store) UnfinishedImports(ctx context.Context) ([]ImportBatch, error) {
	rows, err := s.writer.QueryContext(ctx,
		`SELECT id, source, started_at, prev_retention FROM import_batches
		 WHERE finished_at IS NULL ORDER BY rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ImportBatch
	for rows.Next() {
		var b ImportBatch
		if err := rows.Scan(&b.ID, &b.Source, &b.StartedAtMs, &b.PrevRetention); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UndoImport takes a batch back. Clips the user has since copied again,
// renamed, edited, locked or pinned elsewhere stay where they are.
func (s *Store) UndoImport(ctx context.Context, batchID string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var startedAt int64
	if err := tx.QueryRowContext(ctx, `SELECT started_at FROM import_batches WHERE id = ?`, batchID).Scan(&startedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	plan, err := planUndo(ctx, tx, batchID)
	if err != nil {
		return err
	}

	const inBatch = `SELECT item_id FROM import_changes WHERE batch_id = ? AND created = 0`
	steps := []struct {
		stmt string
		args []any
	}{
		{`UPDATE clip_items SET custom_title = NULL WHERE id IN (SELECT value FROM json_each(?))`, []any{plan.untitle}},
		{`UPDATE clip_items_fts SET custom_title = '' WHERE item_id IN (SELECT value FROM json_each(?))`, []any{plan.untitle}},
		{`UPDATE clip_items SET created_at = ch.prev_created_at, updated_at = ch.prev_updated_at,
			in_history = in_history AND ch.prev_in_history
		  FROM import_changes ch
		  WHERE ch.batch_id = ? AND ch.created = 0 AND ch.item_id = clip_items.id AND ch.updated_at = clip_items.updated_at`, []any{batchID}},
		{`DELETE FROM pinboard_items WHERE item_id IN (SELECT value FROM json_each(?)) AND EXISTS (
			SELECT 1 FROM import_pins p WHERE p.batch_id = ? AND p.item_id = pinboard_items.item_id
			  AND p.pinboard_id = pinboard_items.pinboard_id)`, []any{plan.unpin, batchID}},
		// A clip that only a pinboard held, and that the user took out of it since
		// the import, was still in sight. It moves to the history, as of now so
		// that it is not expired at once. One that a locked pinboard has a copy
		// of must not show there.
		{`UPDATE clip_items SET in_history = 1, updated_at = CAST(unixepoch('subsec') * 1000 AS INTEGER) FROM import_changes ch
		  WHERE ch.batch_id = ? AND ch.created = 0 AND ch.prev_in_history = 0 AND ch.item_id = clip_items.id
		    AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)
		    AND NOT EXISTS (SELECT 1 FROM clip_items l WHERE l.content_hash = clip_items.content_hash
		      AND l.deleted_at IS NULL AND l.id IN (` + lockedItems + `))`, []any{batchID}},
		{`CREATE TEMP TABLE undo_items AS
			SELECT value AS id FROM json_each(?)
			UNION SELECT c.id FROM clip_items c WHERE c.id IN (` + inBatch + `) AND c.in_history = 0
			  AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = c.id)`, []any{plan.drop, batchID}},
		{`CREATE TEMP TABLE undo_apps AS
			SELECT DISTINCT source_app_id AS id FROM clip_items WHERE id IN (SELECT id FROM undo_items)`, nil},
		{`DELETE FROM clip_items_fts WHERE item_id IN (SELECT id FROM undo_items)`, nil},
		{`DELETE FROM clip_items WHERE id IN (SELECT id FROM undo_items)`, nil},
		{`DELETE FROM pinboards WHERE id IN (SELECT pinboard_id FROM import_pinboards WHERE batch_id = ?)
		  AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.pinboard_id = pinboards.id)`, []any{batchID}},
		// Copying from an app stamps it before the clip is stored, so an app
		// stamped since the batch began may be about to be needed.
		{`DELETE FROM source_apps WHERE app_id IN (SELECT id FROM undo_apps) AND updated_at < ?
		  AND NOT EXISTS (SELECT 1 FROM clip_items c WHERE c.source_app_id = source_apps.app_id)`, []any{startedAt}},
		{`DELETE FROM import_batches WHERE id = ?`, []any{batchID}},
		{`DROP TABLE undo_items`, nil},
		{`DROP TABLE undo_apps`, nil},
	}
	for _, step := range steps {
		if _, err := tx.ExecContext(ctx, step.stmt, step.args...); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// The batch is gone, so this is no failure. The next launch sweeps again.
	_, _ = s.GCOrphanBlobs(ctx)
	return nil
}

// undoPlan has the clips to delete, those that lose the title the batch gave
// them, and those that leave the pinboards it put them in, as JSON arrays.
type undoPlan struct{ drop, untitle, unpin string }

func planUndo(ctx context.Context, tx *sql.Tx, batchID string) (undoPlan, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT c.id, ch.created, ch.title_added, ch.title_hash, COALESCE(c.custom_title, ''),
		        c.content_hash = ch.content_hash AND c.id NOT IN (`+lockedItems+`),
		        c.updated_at = ch.updated_at AND NOT EXISTS (
					SELECT 1 FROM pinboard_items pi WHERE pi.item_id = c.id AND NOT EXISTS (
						SELECT 1 FROM import_pins p
						WHERE p.batch_id = ch.batch_id AND p.item_id = pi.item_id AND p.pinboard_id = pi.pinboard_id))
		 FROM import_changes ch JOIN clip_items c ON c.id = ch.item_id WHERE ch.batch_id = ?`, batchID)
	if err != nil {
		return undoPlan{}, err
	}
	defer func() { _ = rows.Close() }()

	drop, untitle, unpin := []string{}, []string{}, []string{}
	for rows.Next() {
		var id, hash, title string
		var created, titleAdded, unchanged, unused bool
		if err := rows.Scan(&id, &created, &titleAdded, &hash, &title, &unchanged, &unused); err != nil {
			return undoPlan{}, err
		}
		sameTitle := titleHash(title) == hash
		if !created && titleAdded && sameTitle {
			untitle = append(untitle, id)
		}
		switch unchanged = unchanged && sameTitle; {
		case created && unchanged && unused:
			drop = append(drop, id)
		case !created && unchanged:
			unpin = append(unpin, id)
		}
	}
	if err := rows.Err(); err != nil {
		return undoPlan{}, err
	}
	var plan undoPlan
	for _, list := range []struct {
		ids  []string
		json *string
	}{{drop, &plan.drop}, {untitle, &plan.untitle}, {unpin, &plan.unpin}} {
		encoded, err := json.Marshal(list.ids)
		if err != nil {
			return undoPlan{}, err
		}
		*list.json = string(encoded)
	}
	return plan, nil
}

func titleHash(title string) string {
	return domain.HashBytes([]byte(title)).String()
}

func queryStrings(ctx context.Context, db interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
