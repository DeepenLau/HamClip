package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

const defaultSearchLimit = 200

var (
	ErrNotFound     = errors.New("storage: not found")
	ErrInvalidInput = errors.New("storage: invalid input")
)

type RawRepresentation struct {
	Format string
	Data   []byte
}

type BlobRefEntry struct {
	Hash domain.BlobHash
	Kind domain.BlobRefKind
}

type UpsertClipInput struct {
	ContentHash     domain.BlobHash
	Kind            domain.ClipKind
	CustomTitle     string
	PlainText       string
	Metadata        domain.ClipMetadata
	SourceAppID     domain.AppID
	CreatedAtMs     int64
	Representations []RawRepresentation
	ExtraBlobRefs   []BlobRefEntry
}

type UpsertClipResult struct {
	ID           domain.ClipItemID
	Deduplicated bool
}

type ClearHistoryResult struct {
	DeletedCount        int64
	RetainedInPinboards int64
	BlobsRemoved        int
}

func (s *Store) UpsertSourceApp(ctx context.Context, app domain.SourceApp) error {
	appID, err := domain.ParseAppID(string(app.AppID))
	if err != nil {
		return ErrInvalidInput
	}
	displayName := strings.TrimSpace(app.DisplayName)
	if displayName == "" || app.UpdatedAtMs < 0 {
		return ErrInvalidInput
	}
	accentHex, err := domain.ParseColorHex(string(app.AccentHex))
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var prevDisplayName string
	err = tx.QueryRowContext(
		ctx,
		`SELECT display_name FROM source_apps WHERE app_id = ?`,
		appID.String(),
	).Scan(&prevDisplayName)
	hadPrev := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO source_apps (app_id, display_name, app_path, accent_hex, icon_path, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(app_id) DO UPDATE SET
			display_name = excluded.display_name,
			app_path = excluded.app_path,
			accent_hex = excluded.accent_hex,
			icon_path = excluded.icon_path,
			updated_at = excluded.updated_at`,
		appID.String(),
		displayName,
		app.AppPath,
		accentHex.String(),
		app.IconPath,
		app.UpdatedAtMs,
	); err != nil {
		return err
	}

	if hadPrev && prevDisplayName != displayName {
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE clip_items_fts
			 SET source_app_name = ?
			 WHERE item_id IN (SELECT id FROM clip_items WHERE source_app_id = ?)`,
			domain.IndexText(displayName),
			appID.String(),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) ListSourceApps(ctx context.Context) ([]domain.SourceApp, error) {
	rows, err := s.reader.QueryContext(
		ctx,
		`SELECT app_id, display_name, app_path, accent_hex, icon_path, updated_at
		 FROM source_apps
		 ORDER BY updated_at DESC, display_name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	apps := make([]domain.SourceApp, 0)
	for rows.Next() {
		var appID, displayName, appPath, accentHex, iconPath string
		var updatedAt int64
		if err := rows.Scan(&appID, &displayName, &appPath, &accentHex, &iconPath, &updatedAt); err != nil {
			return nil, err
		}
		apps = append(apps, domain.SourceApp{
			AppID:       domain.AppID(appID),
			DisplayName: displayName,
			AppPath:     appPath,
			AccentHex:   domain.ColorHex(accentHex),
			IconPath:    s.blobs.AppIconPath(iconPath),
			UpdatedAtMs: updatedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return apps, nil
}

func (s *Store) UpsertClipItem(ctx context.Context, in UpsertClipInput) (UpsertClipResult, error) {
	contentHash, err := domain.ParseBlobHash(string(in.ContentHash))
	if err != nil {
		return UpsertClipResult{}, ErrInvalidInput
	}
	if !in.Kind.Valid() || in.CreatedAtMs <= 0 {
		return UpsertClipResult{}, ErrInvalidInput
	}

	var sourceAppID domain.AppID
	if strings.TrimSpace(string(in.SourceAppID)) != "" {
		sourceAppID, err = domain.ParseAppID(string(in.SourceAppID))
		if err != nil {
			return UpsertClipResult{}, ErrInvalidInput
		}
	}

	for _, raw := range in.Representations {
		if strings.TrimSpace(raw.Format) == "" {
			return UpsertClipResult{}, ErrInvalidInput
		}
	}

	extraRefs, err := collectBlobRefs(in.ExtraBlobRefs, in.Metadata)
	if err != nil {
		return UpsertClipResult{}, ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return UpsertClipResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	var existingAppID string
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, COALESCE(source_app_id, '')
		 FROM clip_items
		 WHERE content_hash = ? AND deleted_at IS NULL
		 ORDER BY updated_at DESC
		 LIMIT 1`,
		contentHash.String(),
	).Scan(&existingID, &existingAppID)
	if err == nil {
		if sourceAppID != "" {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE clip_items
				 SET updated_at = ?, in_history = 1, source_app_id = ?
				 WHERE id = ?`,
				in.CreatedAtMs,
				sourceAppID.String(),
				existingID,
			); err != nil {
				return UpsertClipResult{}, err
			}
			if sourceAppID.String() != existingAppID {
				appName, err := lookupSourceAppName(ctx, tx, sourceAppID)
				if err != nil {
					return UpsertClipResult{}, err
				}
				if _, err := tx.ExecContext(
					ctx,
					`UPDATE clip_items_fts SET source_app_name = ? WHERE item_id = ?`,
					domain.IndexText(appName),
					existingID,
				); err != nil {
					return UpsertClipResult{}, err
				}
			}
		} else {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE clip_items
				 SET updated_at = ?, in_history = 1
				 WHERE id = ?`,
				in.CreatedAtMs,
				existingID,
			); err != nil {
				return UpsertClipResult{}, err
			}
		}
		if err := tx.Commit(); err != nil {
			return UpsertClipResult{}, err
		}
		return UpsertClipResult{
			ID:           domain.ClipItemID(existingID),
			Deduplicated: true,
		}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return UpsertClipResult{}, err
	}

	itemID, err := domain.NewClipItemID()
	if err != nil {
		return UpsertClipResult{}, err
	}

	metadataBytes, err := json.Marshal(in.Metadata)
	if err != nil {
		return UpsertClipResult{}, err
	}

	var sourceAppName string
	if sourceAppID != "" {
		sourceAppName, err = lookupSourceAppName(ctx, tx, sourceAppID)
		if err != nil {
			return UpsertClipResult{}, err
		}
	}

	previewText := domain.TruncatePreview(in.PlainText, domain.PreviewMaxRunes)
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO clip_items (
			id, content_hash, kind, custom_title, plain_text, preview_text,
			metadata_json, source_app_id, in_history, created_at, updated_at, deleted_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, NULL)`,
		itemID.String(),
		contentHash.String(),
		string(in.Kind),
		nullString(in.CustomTitle),
		nullString(in.PlainText),
		previewText,
		string(metadataBytes),
		nullString(sourceAppID.String()),
		in.CreatedAtMs,
		in.CreatedAtMs,
	); err != nil {
		return UpsertClipResult{}, err
	}

	repRefs, err := s.writeRepresentations(ctx, tx, itemID, in.Representations)
	if err != nil {
		return UpsertClipResult{}, err
	}
	allRefs := append(extraRefs, repRefs...)

	for _, ref := range allRefs {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO blob_refs (blob_hash, item_id, kind) VALUES (?, ?, ?)`,
			ref.Hash.String(),
			itemID.String(),
			string(ref.Kind),
		); err != nil {
			return UpsertClipResult{}, err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO clip_items_fts (item_id, custom_title, plain_text, link_meta, file_names, source_app_name)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		itemID.String(),
		domain.IndexText(in.CustomTitle),
		domain.IndexText(in.PlainText),
		domain.IndexText(in.Metadata.LinkSearchText()),
		domain.IndexText(in.Metadata.FileNamesSearchText()),
		domain.IndexText(sourceAppName),
	); err != nil {
		return UpsertClipResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return UpsertClipResult{}, err
	}

	return UpsertClipResult{
		ID:           itemID,
		Deduplicated: false,
	}, nil
}

// writeRepresentations stores an item's representations, moving anything
// over the inline threshold into the blob store, and returns the blob refs
// those blobs need.
func (s *Store) writeRepresentations(
	ctx context.Context,
	tx *sql.Tx,
	itemID domain.ClipItemID,
	raws []RawRepresentation,
) ([]BlobRefEntry, error) {
	refs := make([]BlobRefEntry, 0, len(raws))
	for i, raw := range raws {
		var rep domain.Representation
		var err error
		if len(raw.Data) > domain.InlineThresholdBytes {
			var hash domain.BlobHash
			hash, err = s.blobs.PutBlob(raw.Data)
			if err != nil {
				return nil, err
			}
			rep, err = domain.NewBlobRepresentation(raw.Format, hash, len(raw.Data), i)
			if err == nil {
				refs = append(refs, BlobRefEntry{Hash: hash, Kind: domain.BlobRefRep})
			}
		} else {
			rep, err = domain.NewInlineRepresentation(raw.Format, raw.Data, i)
		}
		if err != nil {
			return nil, err
		}

		var inlineArg any
		var blobHashArg sql.NullString
		if rep.Storage == domain.StorageBlob {
			blobHashArg = sql.NullString{String: rep.BlobHash.String(), Valid: true}
		} else {
			inlineArg = rep.InlineData
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO clip_representations (item_id, format, inline_data, blob_hash, byte_size, sort_order)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			itemID.String(),
			rep.Format,
			inlineArg,
			blobHashArg,
			rep.ByteSize,
			rep.SortOrder,
		); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

type ReplaceClipContentInput struct {
	ContentHash     domain.BlobHash
	Kind            domain.ClipKind
	PlainText       string
	Metadata        domain.ClipMetadata
	Representations []RawRepresentation
	ExtraBlobRefs   []BlobRefEntry
}

// ReplaceClipItemContent swaps an item's content in one transaction. The
// row keeps its id, custom title, source app, pinboard membership and both
// timestamps, so the card neither moves nor loses what the user put on it.
func (s *Store) ReplaceClipItemContent(ctx context.Context, id domain.ClipItemID, in ReplaceClipContentInput) error {
	parsedID, err := domain.ParseClipItemID(string(id))
	if err != nil {
		return ErrInvalidInput
	}
	contentHash, err := domain.ParseBlobHash(string(in.ContentHash))
	if err != nil {
		return ErrInvalidInput
	}
	if !in.Kind.Valid() {
		return ErrInvalidInput
	}
	for _, raw := range in.Representations {
		if strings.TrimSpace(raw.Format) == "" {
			return ErrInvalidInput
		}
	}
	extraRefs, err := collectBlobRefs(in.ExtraBlobRefs, in.Metadata)
	if err != nil {
		return ErrInvalidInput
	}
	metadataBytes, err := json.Marshal(in.Metadata)
	if err != nil {
		return err
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM clip_items WHERE id = ? AND deleted_at IS NULL`,
		parsedID.String(),
	).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	var droppedBlobs int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM blob_refs WHERE item_id = ?`,
		parsedID.String(),
	).Scan(&droppedBlobs); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM clip_representations WHERE item_id = ?`, parsedID.String()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM blob_refs WHERE item_id = ?`, parsedID.String()); err != nil {
		return err
	}

	repRefs, err := s.writeRepresentations(ctx, tx, parsedID, in.Representations)
	if err != nil {
		return err
	}
	for _, ref := range append(extraRefs, repRefs...) {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO blob_refs (blob_hash, item_id, kind) VALUES (?, ?, ?)`,
			ref.Hash.String(),
			parsedID.String(),
			string(ref.Kind),
		); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items
		 SET content_hash = ?, kind = ?, plain_text = ?, preview_text = ?, metadata_json = ?, image_text = NULL
		 WHERE id = ? AND deleted_at IS NULL`,
		contentHash.String(),
		string(in.Kind),
		nullString(in.PlainText),
		domain.TruncatePreview(in.PlainText, domain.PreviewMaxRunes),
		string(metadataBytes),
		parsedID.String(),
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items_fts SET plain_text = ?, link_meta = ?, file_names = ? WHERE item_id = ?`,
		domain.IndexText(in.PlainText),
		domain.IndexText(in.Metadata.LinkSearchText()),
		domain.IndexText(in.Metadata.FileNamesSearchText()),
		parsedID.String(),
	); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	if droppedBlobs > 0 {
		if _, err := s.GCOrphanBlobs(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetClipItem(ctx context.Context, id domain.ClipItemID) (domain.ClipItem, error) {
	parsedID, err := domain.ParseClipItemID(string(id))
	if err != nil {
		return domain.ClipItem{}, ErrInvalidInput
	}

	var item domain.ClipItem
	var rawID, rawHash, rawKind, metadataJSON, rawSourceAppID string
	var inHistoryInt int
	var deletedAt sql.NullInt64

	err = s.reader.QueryRowContext(
		ctx,
		`SELECT id, content_hash, kind, COALESCE(custom_title, ''), COALESCE(plain_text, ''),
		        preview_text, metadata_json, COALESCE(source_app_id, ''), in_history,
		        created_at, updated_at, deleted_at
		 FROM clip_items
		 WHERE id = ? AND deleted_at IS NULL`,
		parsedID.String(),
	).Scan(
		&rawID,
		&rawHash,
		&rawKind,
		&item.CustomTitle,
		&item.PlainText,
		&item.PreviewText,
		&metadataJSON,
		&rawSourceAppID,
		&inHistoryInt,
		&item.CreatedAtMs,
		&item.UpdatedAtMs,
		&deletedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ClipItem{}, ErrNotFound
		}
		return domain.ClipItem{}, err
	}

	if err := json.Unmarshal([]byte(metadataJSON), &item.Metadata); err != nil {
		return domain.ClipItem{}, err
	}

	item.ID = domain.ClipItemID(rawID)
	item.ContentHash = domain.BlobHash(rawHash)
	item.Kind = domain.ClipKind(rawKind)
	item.SourceAppID = domain.AppID(rawSourceAppID)
	item.InHistory = inHistoryInt != 0
	if deletedAt.Valid {
		v := deletedAt.Int64
		item.DeletedAtMs = &v
	}

	repRows, err := s.reader.QueryContext(
		ctx,
		`SELECT format, inline_data, blob_hash, byte_size, sort_order
		 FROM clip_representations
		 WHERE item_id = ?
		 ORDER BY sort_order ASC, id ASC`,
		parsedID.String(),
	)
	if err != nil {
		return domain.ClipItem{}, err
	}
	defer func() { _ = repRows.Close() }()

	reps := make([]domain.Representation, 0)
	for repRows.Next() {
		var format string
		var inlineData []byte
		var blobHash sql.NullString
		var byteSize, sortOrder int
		if err := repRows.Scan(&format, &inlineData, &blobHash, &byteSize, &sortOrder); err != nil {
			return domain.ClipItem{}, err
		}
		rep := domain.Representation{
			Format:    format,
			ByteSize:  byteSize,
			SortOrder: sortOrder,
		}
		if blobHash.Valid {
			rep.Storage = domain.StorageBlob
			rep.BlobHash = domain.BlobHash(blobHash.String)
		} else {
			rep.Storage = domain.StorageInline
			rep.InlineData = inlineData
		}
		reps = append(reps, rep)
	}
	if err := repRows.Err(); err != nil {
		return domain.ClipItem{}, err
	}
	item.Representations = reps

	return item, nil
}

func (s *Store) ReadRepresentationData(rep domain.Representation) ([]byte, error) {
	if err := rep.Validate(); err != nil {
		return nil, ErrInvalidInput
	}
	if rep.Storage == domain.StorageInline {
		out := make([]byte, len(rep.InlineData))
		copy(out, rep.InlineData)
		return out, nil
	}
	return s.blobs.GetBlob(rep.BlobHash)
}

func (s *Store) SearchClips(ctx context.Context, query domain.SearchQuery) ([]domain.ClipCardSummary, error) {
	limit := query.Filters.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	offset := query.Filters.Offset
	if offset < 0 {
		offset = 0
	}

	rawTrimmed := strings.TrimSpace(query.RawText)
	ftsQuery := domain.BuildFTSQuery(rawTrimmed)
	if rawTrimmed != "" && ftsQuery == "" {
		return []domain.ClipCardSummary{}, nil
	}

	var b strings.Builder
	args := make([]any, 0, 8)

	b.WriteString(`SELECT c.id, c.content_hash, c.kind, COALESCE(c.custom_title, ''),
		c.preview_text, c.metadata_json, c.in_history, c.created_at, c.updated_at,
		sa.app_id, sa.display_name, sa.app_path, sa.accent_hex, sa.icon_path, sa.updated_at
		FROM clip_items c`)

	if ftsQuery != "" {
		b.WriteString(` JOIN clip_items_fts ON clip_items_fts.item_id = c.id`)
	}

	if query.Filters.PinboardID != nil {
		pinboardID, err := domain.ParsePinboardID(string(*query.Filters.PinboardID))
		if err != nil {
			return nil, ErrInvalidInput
		}
		b.WriteString(` JOIN pinboard_items pi ON pi.item_id = c.id AND pi.pinboard_id = ?`)
		args = append(args, pinboardID.String())
	}

	b.WriteString(` LEFT JOIN source_apps sa ON sa.app_id = c.source_app_id WHERE c.deleted_at IS NULL`)

	if query.Filters.ItemIDs != nil {
		b.WriteString(` AND c.id IN (SELECT value FROM json_each(?))`)
		ids, err := json.Marshal(query.Filters.ItemIDs)
		if err != nil {
			return nil, err
		}
		args = append(args, string(ids))
	}

	if query.Filters.PinboardID == nil && query.Filters.OnlyHistory {
		b.WriteString(` AND c.in_history = 1`)
	}

	if ftsQuery != "" {
		b.WriteString(` AND clip_items_fts MATCH ?`)
		args = append(args, ftsQuery)
	}

	if len(query.Filters.Kinds) > 0 {
		b.WriteString(` AND c.kind IN (`)
		for i, kind := range query.Filters.Kinds {
			if !kind.Valid() {
				return nil, ErrInvalidInput
			}
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteByte('?')
			args = append(args, string(kind))
		}
		b.WriteByte(')')
	}

	if len(query.Filters.SourceAppIDs) > 0 {
		b.WriteString(` AND c.source_app_id IN (`)
		for i, appID := range query.Filters.SourceAppIDs {
			parsedAppID, err := domain.ParseAppID(string(appID))
			if err != nil {
				return nil, ErrInvalidInput
			}
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteByte('?')
			args = append(args, parsedAppID.String())
		}
		b.WriteByte(')')
	}

	if query.Filters.FromMs != nil {
		b.WriteString(` AND c.updated_at >= ?`)
		args = append(args, *query.Filters.FromMs)
	}
	if query.Filters.ToMs != nil {
		b.WriteString(` AND c.updated_at <= ?`)
		args = append(args, *query.Filters.ToMs)
	}

	if query.Filters.PinboardID != nil && rawTrimmed == "" {
		b.WriteString(` ORDER BY pi.position ASC, pi.pinned_at DESC`)
	} else {
		b.WriteString(` ORDER BY c.updated_at DESC`)
	}

	b.WriteString(` LIMIT ? OFFSET ?`)
	args = append(args, limit, offset)

	rows, err := s.reader.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]domain.ClipCardSummary, 0)
	for rows.Next() {
		var rawID, rawHash, rawKind, customTitle, previewText, metadataJSON string
		var inHistoryInt int
		var createdAt, updatedAt int64
		var saAppID, saName, saPath, saAccent, saIcon sql.NullString
		var saUpdated sql.NullInt64

		if err := rows.Scan(
			&rawID,
			&rawHash,
			&rawKind,
			&customTitle,
			&previewText,
			&metadataJSON,
			&inHistoryInt,
			&createdAt,
			&updatedAt,
			&saAppID,
			&saName,
			&saPath,
			&saAccent,
			&saIcon,
			&saUpdated,
		); err != nil {
			return nil, err
		}

		var meta domain.ClipMetadata
		if err := json.Unmarshal([]byte(metadataJSON), &meta); err != nil {
			return nil, err
		}

		var sourceApp *domain.SourceApp
		if saAppID.Valid {
			sourceApp = &domain.SourceApp{
				AppID:       domain.AppID(saAppID.String),
				DisplayName: saName.String,
				AppPath:     saPath.String,
				AccentHex:   domain.ColorHex(saAccent.String),
				IconPath:    s.blobs.AppIconPath(saIcon.String),
				UpdatedAtMs: saUpdated.Int64,
			}
		}

		results = append(results, domain.ClipCardSummary{
			ID:          domain.ClipItemID(rawID),
			ContentHash: domain.BlobHash(rawHash),
			Kind:        domain.ClipKind(rawKind),
			CustomTitle: customTitle,
			PreviewText: previewText,
			Metadata:    meta,
			SourceApp:   sourceApp,
			InHistory:   inHistoryInt != 0,
			CreatedAtMs: createdAt,
			UpdatedAtMs: updatedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Store) RenameClipItem(ctx context.Context, id domain.ClipItemID, customTitle string) error {
	parsedID, err := domain.ParseClipItemID(string(id))
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items SET custom_title = ? WHERE id = ? AND deleted_at IS NULL`,
		nullString(customTitle),
		parsedID.String(),
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items_fts SET custom_title = ? WHERE item_id = ?`,
		domain.IndexText(customTitle),
		parsedID.String(),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) UpdateClipLinkMeta(ctx context.Context, id domain.ClipItemID, link domain.LinkMeta, extraRefs []BlobRefEntry) error {
	parsedID, err := domain.ParseClipItemID(string(id))
	if err != nil {
		return ErrInvalidInput
	}

	normalized := link
	if normalized.FaviconHash != "" {
		parsedHash, err := domain.ParseBlobHash(string(normalized.FaviconHash))
		if err != nil {
			return ErrInvalidInput
		}
		normalized.FaviconHash = parsedHash
	}
	if normalized.PreviewImageHash != "" {
		parsedHash, err := domain.ParseBlobHash(string(normalized.PreviewImageHash))
		if err != nil {
			return ErrInvalidInput
		}
		normalized.PreviewImageHash = parsedHash
	}

	allRefs, err := collectBlobRefs(extraRefs, domain.ClipMetadata{Link: &normalized})
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var rawKind, metadataJSON string
	err = tx.QueryRowContext(
		ctx,
		`SELECT kind, metadata_json FROM clip_items WHERE id = ? AND deleted_at IS NULL`,
		parsedID.String(),
	).Scan(&rawKind, &metadataJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if domain.ClipKind(rawKind) != domain.KindLink {
		return ErrInvalidInput
	}

	var meta domain.ClipMetadata
	if err := json.Unmarshal([]byte(metadataJSON), &meta); err != nil {
		return err
	}
	if meta.Link != nil {
		if normalized.URL == "" {
			normalized.URL = meta.Link.URL
		}
		if normalized.Host == "" {
			normalized.Host = meta.Link.Host
		}
	}
	meta.Link = &normalized

	updatedJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items SET metadata_json = ? WHERE id = ? AND deleted_at IS NULL`,
		string(updatedJSON),
		parsedID.String(),
	); err != nil {
		return err
	}

	for _, ref := range allRefs {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO blob_refs (blob_hash, item_id, kind) VALUES (?, ?, ?)`,
			ref.Hash.String(),
			parsedID.String(),
			string(ref.Kind),
		); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE clip_items_fts SET link_meta = ? WHERE item_id = ?`,
		domain.IndexText(meta.LinkSearchText()),
		parsedID.String(),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) SoftDeleteClipItems(ctx context.Context, ids []domain.ClipItemID, deletedAtMs int64) error {
	if len(ids) == 0 {
		return nil
	}
	if deletedAtMs <= 0 {
		return ErrInvalidInput
	}
	parsedIDs, err := parseClipItemIDs(ids)
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(
		ctx,
		`UPDATE clip_items SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`,
	)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	for _, id := range parsedIDs {
		if _, err := stmt.ExecContext(ctx, deletedAtMs, id.String()); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) RestoreClipItems(ctx context.Context, ids []domain.ClipItemID) error {
	if len(ids) == 0 {
		return nil
	}
	parsedIDs, err := parseClipItemIDs(ids)
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(
		ctx,
		`UPDATE clip_items SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`,
	)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	for _, id := range parsedIDs {
		if _, err := stmt.ExecContext(ctx, id.String()); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) PurgeSoftDeleted(ctx context.Context) (int64, int, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM clip_items_fts
		 WHERE item_id IN (SELECT id FROM clip_items WHERE deleted_at IS NOT NULL)`,
	); err != nil {
		return 0, 0, err
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM clip_items WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return 0, 0, err
	}
	deletedCount, err := res.RowsAffected()
	if err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}

	blobsRemoved, err := s.GCOrphanBlobs(ctx)
	if err != nil {
		return deletedCount, 0, err
	}
	return deletedCount, blobsRemoved, nil
}

func (s *Store) ClearHistory(ctx context.Context) (ClearHistoryResult, error) {
	return s.clearHistoryRows(ctx, nil)
}

func (s *Store) PruneExpiredHistory(ctx context.Context, cutoffMs int64) (ClearHistoryResult, error) {
	if cutoffMs <= 0 {
		return ClearHistoryResult{}, ErrInvalidInput
	}
	return s.clearHistoryRows(ctx, &cutoffMs)
}

func (s *Store) clearHistoryRows(ctx context.Context, cutoffMs *int64) (ClearHistoryResult, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return ClearHistoryResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var retainRes, deleteRes sql.Result
	if cutoffMs == nil {
		retainRes, err = tx.ExecContext(
			ctx,
			`UPDATE clip_items
			 SET in_history = 0
			 WHERE deleted_at IS NULL AND in_history = 1
			   AND EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)`,
		)
		if err != nil {
			return ClearHistoryResult{}, err
		}
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM clip_items_fts
			 WHERE item_id IN (
				SELECT id FROM clip_items
				WHERE deleted_at IS NULL AND in_history = 1
				  AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)
			 )`,
		); err != nil {
			return ClearHistoryResult{}, err
		}
		deleteRes, err = tx.ExecContext(
			ctx,
			`DELETE FROM clip_items
			 WHERE deleted_at IS NULL AND in_history = 1
			   AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)`,
		)
		if err != nil {
			return ClearHistoryResult{}, err
		}
	} else {
		retainRes, err = tx.ExecContext(
			ctx,
			`UPDATE clip_items
			 SET in_history = 0
			 WHERE deleted_at IS NULL AND in_history = 1 AND updated_at < ?
			   AND EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)`,
			*cutoffMs,
		)
		if err != nil {
			return ClearHistoryResult{}, err
		}
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM clip_items_fts
			 WHERE item_id IN (
				SELECT id FROM clip_items
				WHERE deleted_at IS NULL AND in_history = 1 AND updated_at < ?
				  AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)
			 )`,
			*cutoffMs,
		); err != nil {
			return ClearHistoryResult{}, err
		}
		deleteRes, err = tx.ExecContext(
			ctx,
			`DELETE FROM clip_items
			 WHERE deleted_at IS NULL AND in_history = 1 AND updated_at < ?
			   AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)`,
			*cutoffMs,
		)
		if err != nil {
			return ClearHistoryResult{}, err
		}
	}

	retainedCount, err := retainRes.RowsAffected()
	if err != nil {
		return ClearHistoryResult{}, err
	}
	deletedCount, err := deleteRes.RowsAffected()
	if err != nil {
		return ClearHistoryResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return ClearHistoryResult{}, err
	}

	blobsRemoved, err := s.GCOrphanBlobs(ctx)
	if err != nil {
		return ClearHistoryResult{
			DeletedCount:        deletedCount,
			RetainedInPinboards: retainedCount,
		}, err
	}

	return ClearHistoryResult{
		DeletedCount:        deletedCount,
		RetainedInPinboards: retainedCount,
		BlobsRemoved:        blobsRemoved,
	}, nil
}

func (s *Store) CreatePinboard(ctx context.Context, name string, colorHex domain.ColorHex, createdAtMs int64) (domain.Pinboard, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || createdAtMs <= 0 {
		return domain.Pinboard{}, ErrInvalidInput
	}
	parsedColor, err := domain.ParseColorHex(string(colorHex))
	if err != nil {
		return domain.Pinboard{}, ErrInvalidInput
	}

	id, err := domain.NewPinboardID()
	if err != nil {
		return domain.Pinboard{}, err
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return domain.Pinboard{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var nextOrder int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM pinboards`).Scan(&nextOrder); err != nil {
		return domain.Pinboard{}, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO pinboards (id, name, color_hex, sort_order, created_at) VALUES (?, ?, ?, ?, ?)`,
		id.String(),
		trimmedName,
		parsedColor.String(),
		nextOrder,
		createdAtMs,
	); err != nil {
		return domain.Pinboard{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.Pinboard{}, err
	}

	return domain.Pinboard{
		ID:          id,
		Name:        trimmedName,
		ColorHex:    parsedColor,
		SortOrder:   nextOrder,
		CreatedAtMs: createdAtMs,
	}, nil
}

func (s *Store) ListPinboards(ctx context.Context) ([]domain.Pinboard, error) {
	rows, err := s.reader.QueryContext(
		ctx,
		`SELECT id, name, color_hex, sort_order, created_at
		 FROM pinboards
		 ORDER BY sort_order ASC, created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	pinboards := make([]domain.Pinboard, 0)
	for rows.Next() {
		var id, name, colorHex string
		var sortOrder int
		var createdAt int64
		if err := rows.Scan(&id, &name, &colorHex, &sortOrder, &createdAt); err != nil {
			return nil, err
		}
		pinboards = append(pinboards, domain.Pinboard{
			ID:          domain.PinboardID(id),
			Name:        name,
			ColorHex:    domain.ColorHex(colorHex),
			SortOrder:   sortOrder,
			CreatedAtMs: createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return pinboards, nil
}

func (s *Store) RenamePinboard(ctx context.Context, id domain.PinboardID, name string) error {
	parsedID, err := domain.ParsePinboardID(string(id))
	if err != nil {
		return ErrInvalidInput
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return ErrInvalidInput
	}

	res, err := s.writer.ExecContext(
		ctx,
		`UPDATE pinboards SET name = ? WHERE id = ?`,
		trimmedName,
		parsedID.String(),
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdatePinboardColor(ctx context.Context, id domain.PinboardID, colorHex domain.ColorHex) error {
	parsedID, err := domain.ParsePinboardID(string(id))
	if err != nil {
		return ErrInvalidInput
	}
	parsedColor, err := domain.ParseColorHex(string(colorHex))
	if err != nil {
		return ErrInvalidInput
	}

	res, err := s.writer.ExecContext(
		ctx,
		`UPDATE pinboards SET color_hex = ? WHERE id = ?`,
		parsedColor.String(),
		parsedID.String(),
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ReorderPinboards(ctx context.Context, orderedIDs []domain.PinboardID) error {
	if len(orderedIDs) == 0 {
		return nil
	}
	seen := make(map[domain.PinboardID]struct{}, len(orderedIDs))
	parsed := make([]domain.PinboardID, 0, len(orderedIDs))
	for _, raw := range orderedIDs {
		id, err := domain.ParsePinboardID(string(raw))
		if err != nil {
			return ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			return ErrInvalidInput
		}
		seen[id] = struct{}{}
		parsed = append(parsed, id)
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for i, id := range parsed {
		res, err := tx.ExecContext(ctx, `UPDATE pinboards SET sort_order = ? WHERE id = ?`, i, id.String())
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrNotFound
		}
	}

	return tx.Commit()
}

func (s *Store) DeletePinboard(ctx context.Context, id domain.PinboardID) error {
	parsedID, err := domain.ParsePinboardID(string(id))
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM pinboards WHERE id = ?`, parsedID.String())
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM clip_items_fts
		 WHERE item_id IN (
			SELECT id FROM clip_items c
			WHERE c.in_history = 0
			  AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = c.id)
		 )`,
	); err != nil {
		return err
	}

	orphanRes, err := tx.ExecContext(
		ctx,
		`DELETE FROM clip_items
		 WHERE in_history = 0
		   AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = clip_items.id)`,
	)
	if err != nil {
		return err
	}
	orphansDeleted, err := orphanRes.RowsAffected()
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	if orphansDeleted > 0 {
		if _, err := s.GCOrphanBlobs(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) PinItem(ctx context.Context, pinboardID domain.PinboardID, itemID domain.ClipItemID, pinnedAtMs int64) error {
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

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM pinboards WHERE id = ?`, parsedPinboardID.String()).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM clip_items WHERE id = ? AND deleted_at IS NULL`, parsedItemID.String()).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	err = tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM pinboard_items WHERE pinboard_id = ? AND item_id = ?`,
		parsedPinboardID.String(),
		parsedItemID.String(),
	).Scan(&exists)
	if err == nil {
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var nextPos int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM pinboard_items WHERE pinboard_id = ?`,
		parsedPinboardID.String(),
	).Scan(&nextPos); err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO pinboard_items (pinboard_id, item_id, position, pinned_at) VALUES (?, ?, ?, ?)`,
		parsedPinboardID.String(),
		parsedItemID.String(),
		nextPos,
		pinnedAtMs,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) UnpinItem(ctx context.Context, pinboardID domain.PinboardID, itemID domain.ClipItemID) error {
	parsedPinboardID, err := domain.ParsePinboardID(string(pinboardID))
	if err != nil {
		return ErrInvalidInput
	}
	parsedItemID, err := domain.ParseClipItemID(string(itemID))
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM pinboard_items WHERE pinboard_id = ? AND item_id = ?`,
		parsedPinboardID.String(),
		parsedItemID.String(),
	); err != nil {
		return err
	}

	var orphaned int
	err = tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM clip_items c
		 WHERE c.id = ? AND c.in_history = 0
		   AND NOT EXISTS (SELECT 1 FROM pinboard_items pi WHERE pi.item_id = c.id)`,
		parsedItemID.String(),
	).Scan(&orphaned)
	shouldGC := false
	if err == nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM clip_items_fts WHERE item_id = ?`, parsedItemID.String()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM clip_items WHERE id = ?`, parsedItemID.String()); err != nil {
			return err
		}
		shouldGC = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	if shouldGC {
		if _, err := s.GCOrphanBlobs(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ReorderPinboardItems(ctx context.Context, pinboardID domain.PinboardID, orderedItemIDs []domain.ClipItemID) error {
	parsedPinboardID, err := domain.ParsePinboardID(string(pinboardID))
	if err != nil {
		return ErrInvalidInput
	}

	seen := make(map[domain.ClipItemID]struct{}, len(orderedItemIDs))
	parsedItemIDs := make([]domain.ClipItemID, 0, len(orderedItemIDs))
	for _, raw := range orderedItemIDs {
		id, err := domain.ParseClipItemID(string(raw))
		if err != nil {
			return ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			return ErrInvalidInput
		}
		seen[id] = struct{}{}
		parsedItemIDs = append(parsedItemIDs, id)
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM pinboards WHERE id = ?`, parsedPinboardID.String()).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	for i, itemID := range parsedItemIDs {
		res, err := tx.ExecContext(
			ctx,
			`UPDATE pinboard_items SET position = ? WHERE pinboard_id = ? AND item_id = ?`,
			i,
			parsedPinboardID.String(),
			itemID.String(),
		)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrNotFound
		}
	}

	return tx.Commit()
}

func (s *Store) BulkInsertClipItems(ctx context.Context, inputs []UpsertClipInput) (int, error) {
	if len(inputs) == 0 {
		return 0, nil
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	appNames := make(map[domain.AppID]string)
	appRows, err := tx.QueryContext(ctx, `SELECT app_id, display_name FROM source_apps`)
	if err != nil {
		return 0, err
	}
	for appRows.Next() {
		var id, name string
		if err := appRows.Scan(&id, &name); err != nil {
			_ = appRows.Close()
			return 0, err
		}
		appNames[domain.AppID(id)] = name
	}
	if err := appRows.Err(); err != nil {
		_ = appRows.Close()
		return 0, err
	}
	_ = appRows.Close()

	itemStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_items (
			id, content_hash, kind, custom_title, plain_text, preview_text,
			metadata_json, source_app_id, in_history, created_at, updated_at, deleted_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, NULL)
	`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = itemStmt.Close() }()

	repStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_representations (item_id, format, inline_data, blob_hash, byte_size, sort_order)
		VALUES (?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = repStmt.Close() }()

	ftsStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_items_fts (item_id, custom_title, plain_text, link_meta, file_names, source_app_name)
		VALUES (?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = ftsStmt.Close() }()

	for _, in := range inputs {
		contentHash, err := domain.ParseBlobHash(string(in.ContentHash))
		if err != nil || !in.Kind.Valid() || in.CreatedAtMs <= 0 {
			return 0, ErrInvalidInput
		}
		id, err := domain.NewClipItemID()
		if err != nil {
			return 0, err
		}
		metaJSON, err := json.Marshal(in.Metadata)
		if err != nil {
			return 0, err
		}

		var nullTitle any
		if trimmedTitle := strings.TrimSpace(in.CustomTitle); trimmedTitle != "" {
			nullTitle = trimmedTitle
		}
		var nullAppID any
		var sourceAppName string
		if strings.TrimSpace(string(in.SourceAppID)) != "" {
			parsedAppID, err := domain.ParseAppID(string(in.SourceAppID))
			if err != nil {
				return 0, ErrInvalidInput
			}
			nullAppID = parsedAppID.String()
			sourceAppName = appNames[parsedAppID]
		}

		preview := domain.TruncatePreview(in.PlainText, domain.PreviewMaxRunes)
		if _, err := itemStmt.ExecContext(
			ctx,
			id.String(),
			contentHash.String(),
			string(in.Kind),
			nullTitle,
			in.PlainText,
			preview,
			string(metaJSON),
			nullAppID,
			in.CreatedAtMs,
			in.CreatedAtMs,
		); err != nil {
			return 0, err
		}

		for sortOrder, rep := range in.Representations {
			format := strings.TrimSpace(rep.Format)
			if format == "" {
				return 0, ErrInvalidInput
			}
			if len(rep.Data) <= domain.InlineThresholdBytes {
				if _, err := repStmt.ExecContext(ctx, id.String(), format, rep.Data, nil, len(rep.Data), sortOrder); err != nil {
					return 0, err
				}
			} else {
				blobHash, err := s.blobs.PutBlob(rep.Data)
				if err != nil {
					return 0, err
				}
				if _, err := repStmt.ExecContext(ctx, id.String(), format, nil, blobHash.String(), len(rep.Data), sortOrder); err != nil {
					return 0, err
				}
			}
		}

		if _, err := ftsStmt.ExecContext(
			ctx,
			id.String(),
			domain.IndexText(in.CustomTitle),
			domain.IndexText(in.PlainText),
			domain.IndexText(in.Metadata.LinkSearchText()),
			domain.IndexText(in.Metadata.FileNamesSearchText()),
			domain.IndexText(sourceAppName),
		); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(inputs), nil
}

func collectBlobRefs(extra []BlobRefEntry, meta domain.ClipMetadata) ([]BlobRefEntry, error) {
	out := make([]BlobRefEntry, 0, len(extra)+3)
	for _, ref := range extra {
		if !ref.Kind.Valid() {
			return nil, ErrInvalidInput
		}
		hash, err := domain.ParseBlobHash(string(ref.Hash))
		if err != nil {
			return nil, ErrInvalidInput
		}
		out = append(out, BlobRefEntry{Hash: hash, Kind: ref.Kind})
	}
	if meta.Image != nil && meta.Image.ThumbHash != "" {
		hash, err := domain.ParseBlobHash(string(meta.Image.ThumbHash))
		if err != nil {
			return nil, ErrInvalidInput
		}
		out = append(out, BlobRefEntry{Hash: hash, Kind: domain.BlobRefThumb})
	}
	if meta.Link != nil {
		if meta.Link.FaviconHash != "" {
			hash, err := domain.ParseBlobHash(string(meta.Link.FaviconHash))
			if err != nil {
				return nil, ErrInvalidInput
			}
			out = append(out, BlobRefEntry{Hash: hash, Kind: domain.BlobRefFavicon})
		}
		if meta.Link.PreviewImageHash != "" {
			hash, err := domain.ParseBlobHash(string(meta.Link.PreviewImageHash))
			if err != nil {
				return nil, ErrInvalidInput
			}
			out = append(out, BlobRefEntry{Hash: hash, Kind: domain.BlobRefLinkPreview})
		}
	}
	return out, nil
}

func lookupSourceAppName(ctx context.Context, tx *sql.Tx, appID domain.AppID) (string, error) {
	var displayName string
	err := tx.QueryRowContext(ctx, `SELECT display_name FROM source_apps WHERE app_id = ?`, appID.String()).Scan(&displayName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return displayName, nil
}

func parseClipItemIDs(ids []domain.ClipItemID) ([]domain.ClipItemID, error) {
	out := make([]domain.ClipItemID, 0, len(ids))
	for _, raw := range ids {
		parsed, err := domain.ParseClipItemID(string(raw))
		if err != nil {
			return nil, err
		}
		out = append(out, parsed)
	}
	return out, nil
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
