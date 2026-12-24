package storage

import (
	"context"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// FileBookmark is the stored right to read one file of a clip.
type FileBookmark struct {
	Path string
	Data []byte
}

// PutFileBookmarks stores bookmarks of the clip's files, replacing the ones
// of the same paths.
func (s *Store) PutFileBookmarks(ctx context.Context, id domain.ClipItemID, bookmarks []FileBookmark) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, b := range bookmarks {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO file_bookmarks (item_id, path, bookmark) VALUES (?, ?, ?)
			 ON CONFLICT (item_id, path) DO UPDATE SET bookmark = excluded.bookmark`,
			id.String(), b.Path, b.Data,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) FileBookmarks(ctx context.Context, id domain.ClipItemID) ([]FileBookmark, error) {
	rows, err := s.reader.QueryContext(
		ctx, `SELECT path, bookmark FROM file_bookmarks WHERE item_id = ? ORDER BY path`, id.String(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileBookmark
	for rows.Next() {
		var b FileBookmark
		if err := rows.Scan(&b.Path, &b.Data); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
