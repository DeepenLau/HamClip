package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// DBFileName is the SQLite database at the root of the data directory. It
// is what tells a real data directory from an empty one.
const DBFileName = "hamclip.sqlite"

const (
	writerPragmas = "_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)"
	readerPragmas = "_pragma=query_only(1)&_pragma=busy_timeout(5000)"
)

type Store struct {
	writer  *sql.DB
	reader  *sql.DB
	blobs   *BlobStore
	dataDir string
}

type migration struct {
	version int
	stmts   []string
}

var schemaMigrations = []migration{
	{
		version: 1,
		stmts: []string{
			`CREATE TABLE source_apps (
				app_id TEXT PRIMARY KEY,
				display_name TEXT NOT NULL,
				app_path TEXT NOT NULL DEFAULT '',
				accent_hex TEXT NOT NULL,
				icon_path TEXT NOT NULL DEFAULT '',
				updated_at INTEGER NOT NULL
			)`,
			`CREATE TABLE clip_items (
				id TEXT PRIMARY KEY,
				content_hash TEXT NOT NULL,
				kind TEXT NOT NULL CHECK (kind IN ('text', 'rich_text', 'link', 'image', 'file', 'color')),
				custom_title TEXT,
				plain_text TEXT,
				preview_text TEXT NOT NULL DEFAULT '',
				metadata_json TEXT NOT NULL,
				source_app_id TEXT REFERENCES source_apps(app_id),
				in_history INTEGER NOT NULL DEFAULT 1,
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				deleted_at INTEGER
			)`,
			`CREATE INDEX idx_clip_items_history
				ON clip_items(updated_at DESC)
				WHERE deleted_at IS NULL AND in_history = 1`,
			`CREATE INDEX idx_clip_items_hash
				ON clip_items(content_hash)
				WHERE deleted_at IS NULL`,
			`CREATE INDEX idx_clip_items_kind_updated
				ON clip_items(kind, updated_at DESC)
				WHERE deleted_at IS NULL`,
			`CREATE INDEX idx_clip_items_source_updated
				ON clip_items(source_app_id, updated_at DESC)
				WHERE deleted_at IS NULL`,
			`CREATE TABLE clip_representations (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				format TEXT NOT NULL,
				inline_data BLOB,
				blob_hash TEXT,
				byte_size INTEGER NOT NULL,
				sort_order INTEGER NOT NULL,
				CHECK ((inline_data IS NULL) != (blob_hash IS NULL))
			)`,
			`CREATE INDEX idx_clip_reps_item ON clip_representations(item_id, sort_order)`,
			`CREATE TABLE pinboards (
				id TEXT PRIMARY KEY,
				name TEXT NOT NULL,
				color_hex TEXT NOT NULL,
				sort_order INTEGER NOT NULL,
				created_at INTEGER NOT NULL
			)`,
			`CREATE TABLE pinboard_items (
				pinboard_id TEXT NOT NULL REFERENCES pinboards(id) ON DELETE CASCADE,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				position INTEGER NOT NULL,
				pinned_at INTEGER NOT NULL,
				PRIMARY KEY (pinboard_id, item_id)
			)`,
			`CREATE INDEX idx_pinboard_items_order ON pinboard_items(pinboard_id, position ASC)`,
			`CREATE TABLE blob_refs (
				blob_hash TEXT NOT NULL,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				kind TEXT NOT NULL CHECK (kind IN ('rep', 'thumb', 'link_preview', 'favicon')),
				PRIMARY KEY (blob_hash, item_id, kind)
			)`,
			`CREATE VIRTUAL TABLE clip_items_fts USING fts5(
				item_id UNINDEXED,
				custom_title,
				plain_text,
				link_meta,
				file_names,
				source_app_name,
				tokenize = 'unicode61 remove_diacritics 2'
			)`,
		},
	},
	{
		version: 2,
		stmts: []string{
			// NULL until the image has been read, empty when it has no text.
			`ALTER TABLE clip_items ADD COLUMN image_text TEXT`,
			`CREATE INDEX idx_clip_items_unread_images
				ON clip_items(updated_at DESC)
				WHERE kind = 'image' AND image_text IS NULL AND deleted_at IS NULL`,
		},
	},
	{
		version: 3,
		stmts: []string{
			`ALTER TABLE pinboards ADD COLUMN is_locked INTEGER NOT NULL DEFAULT 0`,
		},
	},
	{
		version: 4,
		stmts: []string{
			`CREATE TABLE file_bookmarks (
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				path TEXT NOT NULL,
				bookmark BLOB NOT NULL,
				PRIMARY KEY (item_id, path)
			)`,
		},
	},
	{
		version: 5,
		stmts: []string{
			// Deleting a clip looks for it in every table that refers to it.
			// Without these, deleting many takes time in the square of them.
			`CREATE INDEX idx_blob_refs_item ON blob_refs(item_id)`,
			`CREATE INDEX idx_pinboard_items_item ON pinboard_items(item_id)`,
			`CREATE TABLE import_batches (
				id TEXT PRIMARY KEY,
				source TEXT NOT NULL,
				started_at INTEGER NOT NULL,
				finished_at INTEGER,
				-- How long the history was kept before, empty if that did not change.
				prev_retention TEXT NOT NULL
			)`,
			// Which clip each entry of a source became, so that importing
			// again skips it.
			`CREATE TABLE import_entries (
				source TEXT NOT NULL,
				source_key TEXT NOT NULL,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				batch_id TEXT NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
				PRIMARY KEY (source, source_key)
			)`,
			`CREATE INDEX idx_import_entries_item ON import_entries(item_id)`,
			`CREATE INDEX idx_import_entries_batch ON import_entries(batch_id)`,
			// What a batch did to a clip. The hashes and updated_at are as the
			// batch left them, which tells whether the user changed the clip
			// since. The prev columns are NULL for a clip the batch created.
			`CREATE TABLE import_changes (
				batch_id TEXT NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				created INTEGER NOT NULL,
				title_added INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				content_hash TEXT NOT NULL,
				title_hash TEXT NOT NULL,
				prev_created_at INTEGER,
				prev_updated_at INTEGER,
				prev_in_history INTEGER,
				PRIMARY KEY (batch_id, item_id)
			)`,
			`CREATE INDEX idx_import_changes_item ON import_changes(item_id)`,
			`CREATE TABLE import_pinboards (
				source TEXT NOT NULL,
				source_key TEXT NOT NULL,
				pinboard_id TEXT NOT NULL REFERENCES pinboards(id) ON DELETE CASCADE,
				batch_id TEXT NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
				PRIMARY KEY (source, source_key)
			)`,
			`CREATE INDEX idx_import_pinboards_board ON import_pinboards(pinboard_id)`,
			`CREATE INDEX idx_import_pinboards_batch ON import_pinboards(batch_id)`,
			`CREATE TABLE import_pins (
				batch_id TEXT NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
				item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
				pinboard_id TEXT NOT NULL REFERENCES pinboards(id) ON DELETE CASCADE,
				PRIMARY KEY (batch_id, item_id, pinboard_id)
			)`,
			`CREATE INDEX idx_import_pins_item ON import_pins(item_id)`,
			`CREATE INDEX idx_import_pins_board ON import_pins(pinboard_id)`,
		},
	},
}

func Open(ctx context.Context, dataDir string) (*Store, error) {
	trimmedDir := strings.TrimSpace(dataDir)
	if trimmedDir == "" {
		return nil, ErrInvalidInput
	}
	if err := os.MkdirAll(trimmedDir, 0o755); err != nil {
		return nil, err
	}

	blobs := NewBlobStore(trimmedDir)
	if err := blobs.ensureDirs(); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(trimmedDir, DBFileName)
	writerDSN, err := buildSQLiteDSN(dbPath, writerPragmas)
	if err != nil {
		return nil, err
	}
	readerDSN, err := buildSQLiteDSN(dbPath, readerPragmas)
	if err != nil {
		return nil, err
	}

	writer, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	if err := writer.PingContext(ctx); err != nil {
		_ = writer.Close()
		return nil, err
	}

	var journalMode string
	if err := writer.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		_ = writer.Close()
		return nil, err
	}
	if !strings.EqualFold(journalMode, "wal") {
		_ = writer.Close()
		return nil, fmt.Errorf("storage: expected WAL journal_mode, got %q", journalMode)
	}

	if err := runMigrations(ctx, writer); err != nil {
		_ = writer.Close()
		return nil, err
	}

	reader, err := sql.Open("sqlite", readerDSN)
	if err != nil {
		_ = writer.Close()
		return nil, err
	}
	reader.SetMaxOpenConns(4)
	reader.SetMaxIdleConns(4)

	if err := reader.PingContext(ctx); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return nil, err
	}

	return &Store{
		writer:  writer,
		reader:  reader,
		blobs:   blobs,
		dataDir: trimmedDir,
	}, nil
}

func (s *Store) Close() error {
	var readerErr, writerErr error
	if s.reader != nil {
		readerErr = s.reader.Close()
	}
	if s.writer != nil {
		writerErr = s.writer.Close()
	}
	return errors.Join(readerErr, writerErr)
}

func (s *Store) Blobs() *BlobStore {
	return s.blobs
}

func buildSQLiteDSN(dbPath string, rawQuery string) (string, error) {
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return "", err
	}
	slashPath := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := url.URL{
		Scheme:   "file",
		Path:     slashPath,
		RawQuery: rawQuery,
	}
	return u.String(), nil
}

func runMigrations(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at INTEGER NOT NULL
		)
	`); err != nil {
		return err
	}

	applied := make(map[int]bool)
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			_ = rows.Close()
			return err
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, m := range schemaMigrations {
		if applied[m.version] {
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		for _, stmt := range m.stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("storage: migration %d failed: %w", m.version, err)
			}
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			m.version,
			time.Now().UnixMilli(),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("storage: record migration %d failed: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
