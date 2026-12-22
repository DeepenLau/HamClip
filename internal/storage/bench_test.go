package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

type searchPerfCase struct {
	name  string
	query domain.SearchQuery
}

func perfCases() []searchPerfCase {
	terminalID := domain.AppID("com.apple.Terminal")
	return []searchPerfCase{
		{
			name: "CJK-2char(剪贴)",
			query: domain.SearchQuery{
				RawText: "剪贴",
				Filters: domain.SearchFilters{OnlyHistory: true, Limit: 200},
			},
		},
		{
			name: "CJK-4char(剪贴板管)",
			query: domain.SearchQuery{
				RawText: "剪贴板管",
				Filters: domain.SearchFilters{OnlyHistory: true, Limit: 200},
			},
		},
		{
			name: "EN-prefix(sqlite)",
			query: domain.SearchQuery{
				RawText: "sqlite",
				Filters: domain.SearchFilters{OnlyHistory: true, Limit: 200},
			},
		},
		{
			name: "Filtered(配置+text+Terminal)",
			query: domain.SearchQuery{
				RawText: "配置",
				Filters: domain.SearchFilters{
					Kinds:        []domain.ClipKind{domain.KindText},
					SourceAppIDs: []domain.AppID{terminalID},
					OnlyHistory:  true,
					Limit:        200,
				},
			},
		},
	}
}

func seed10kStore(tb testing.TB) *Store {
	tb.Helper()
	ctx := context.Background()
	store, err := Open(ctx, tb.TempDir())
	if err != nil {
		tb.Fatalf("Open failed: %v", err)
	}
	tb.Cleanup(func() {
		if err := store.Close(); err != nil {
			tb.Errorf("Close failed: %v", err)
		}
	})

	apps := []domain.SourceApp{
		{AppID: "com.apple.Terminal", DisplayName: "Terminal", AppPath: "/System/Applications/Utilities/Terminal.app", AccentHex: "#1E1E1E", UpdatedAtMs: 1700000000000},
		{AppID: "com.microsoft.VSCode", DisplayName: "VS Code", AppPath: "/Applications/Visual Studio Code.app", AccentHex: "#007ACC", UpdatedAtMs: 1700000000000},
		{AppID: "com.apple.Safari", DisplayName: "Safari", AppPath: "/Applications/Safari.app", AccentHex: "#0066CC", UpdatedAtMs: 1700000000000},
		{AppID: "com.figma.Desktop", DisplayName: "Figma", AppPath: "/Applications/Figma.app", AccentHex: "#A259FF", UpdatedAtMs: 1700000000000},
	}
	for _, app := range apps {
		if err := store.UpsertSourceApp(ctx, app); err != nil {
			tb.Fatalf("UpsertSourceApp failed: %v", err)
		}
	}

	zhPhrases := []string{
		"桌面剪贴板管理器性能测试记录",
		"系统配置文件备份与热重载方案",
		"跨平台零依赖本地存储架构设计",
		"快速检索历史条目与多选粘贴流程",
		"前端渲染管线与触控板惯性滚动优化",
		"快捷键冲突检测及辅助功能权限引导",
		"剪贴历史清理保留固定看板数据",
		"数据库迁移脚本与孤儿文件回收策略",
	}
	enPhrases := []string{
		"sqlite wal mode reader pool concurrency",
		"golang zero cgo desktop panel rendering",
		"clipboard history deduplication sha256 hash",
		"fts5 unicode61 tokenizer bigram query plan",
		"accessibility permission direct paste event",
		"pinboard custom ordering drag and drop",
		"screen sharing content protection toggle",
		"macos universal binary notarization script",
	}
	kinds := []domain.ClipKind{
		domain.KindText,
		domain.KindText,
		domain.KindText,
		domain.KindRichText,
		domain.KindLink,
		domain.KindFile,
		domain.KindColor,
		domain.KindImage,
	}

	rng := rand.New(rand.NewSource(20260401))

	tx, err := store.writer.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatalf("BeginTx failed: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	itemStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_items (
			id, content_hash, kind, custom_title, plain_text, preview_text,
			metadata_json, source_app_id, in_history, created_at, updated_at, deleted_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, NULL)
	`)
	if err != nil {
		tb.Fatalf("prepare itemStmt failed: %v", err)
	}
	defer func() { _ = itemStmt.Close() }()

	repStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_representations (item_id, format, inline_data, blob_hash, byte_size, sort_order)
		VALUES (?, ?, ?, NULL, ?, 0)
	`)
	if err != nil {
		tb.Fatalf("prepare repStmt failed: %v", err)
	}
	defer func() { _ = repStmt.Close() }()

	ftsStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clip_items_fts (item_id, custom_title, plain_text, link_meta, file_names, source_app_name)
		VALUES (?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		tb.Fatalf("prepare ftsStmt failed: %v", err)
	}
	defer func() { _ = ftsStmt.Close() }()

	const totalRows = 10000
	baseTs := int64(1700000000000)

	for i := 0; i < totalRows; i++ {
		app := apps[rng.Intn(len(apps))]
		kind := kinds[rng.Intn(len(kinds))]
		zh := zhPhrases[rng.Intn(len(zhPhrases))]
		en := enPhrases[rng.Intn(len(enPhrases))]

		plain := fmt.Sprintf("[%05d] %s — %s", i, zh, en)
		customTitle := ""
		if i%25 == 0 {
			customTitle = fmt.Sprintf("重要片段-%04d", i)
		}

		var meta domain.ClipMetadata
		switch kind {
		case domain.KindLink:
			meta.Link = &domain.LinkMeta{
				URL:       fmt.Sprintf("https://docs.openpaste.dev/p/%d", i),
				Host:      "docs.openpaste.dev",
				PageTitle: zh,
			}
		case domain.KindFile:
			meta.File = &domain.FileMeta{
				Paths:       []string{fmt.Sprintf("/Users/someone/docs/file_%05d.md", i)},
				PrimaryName: fmt.Sprintf("file_%05d.md", i),
			}
		case domain.KindColor:
			meta.Color = &domain.ColorMeta{Hex: "#336699", Red: 0.2, Green: 0.4, Blue: 0.6, Alpha: 1}
		default:
			meta.Text = &domain.TextMeta{CharCount: len([]rune(plain)), LineCount: 1}
		}

		metaJSON, err := json.Marshal(meta)
		if err != nil {
			tb.Fatalf("json.Marshal failed: %v", err)
		}

		id := fmt.Sprintf("clip-%06d", i)
		hash := domain.HashBytes([]byte(plain))
		preview := domain.TruncatePreview(plain, domain.PreviewMaxRunes)
		ts := baseTs + int64(i)*1000

		if _, err := itemStmt.ExecContext(
			ctx,
			id,
			hash.String(),
			string(kind),
			nullString(customTitle),
			plain,
			preview,
			string(metaJSON),
			app.AppID.String(),
			ts,
			ts,
		); err != nil {
			tb.Fatalf("insert clip_items[%d] failed: %v", i, err)
		}

		rawBytes := []byte(plain)
		if _, err := repStmt.ExecContext(ctx, id, "text/plain", rawBytes, len(rawBytes)); err != nil {
			tb.Fatalf("insert clip_representations[%d] failed: %v", i, err)
		}

		if _, err := ftsStmt.ExecContext(
			ctx,
			id,
			domain.IndexText(customTitle),
			domain.IndexText(plain),
			domain.IndexText(meta.LinkSearchText()),
			domain.IndexText(meta.FileNamesSearchText()),
			domain.IndexText(app.DisplayName),
		); err != nil {
			tb.Fatalf("insert clip_items_fts[%d] failed: %v", i, err)
		}
	}

	if err := tx.Commit(); err != nil {
		tb.Fatalf("Commit failed: %v", err)
	}

	return store
}

func TestSearchClips10kPerformanceGate(t *testing.T) {
	ctx := context.Background()
	store := seed10kStore(t)
	cases := perfCases()

	for _, tc := range cases {
		if _, err := store.SearchClips(ctx, tc.query); err != nil {
			t.Fatalf("warmup %s failed: %v", tc.name, err)
		}
	}

	const runs = 7
	const p50Budget = 100 * time.Millisecond

	for _, tc := range cases {
		durations := make([]time.Duration, runs)
		matchCount := 0
		for r := 0; r < runs; r++ {
			start := time.Now()
			results, err := store.SearchClips(ctx, tc.query)
			durations[r] = time.Since(start)
			if err != nil {
				t.Fatalf("case %s run %d failed: %v", tc.name, r, err)
			}
			if len(results) == 0 {
				t.Fatalf("case %s run %d returned 0 matches", tc.name, r)
			}
			matchCount = len(results)
		}

		slices.Sort(durations)
		p50 := durations[runs/2]
		minDur := durations[0]
		maxDur := durations[runs-1]

		t.Logf("%s: p50=%v range=[%v..%v] runs=%d matches=%d", tc.name, p50, minDur, maxDur, runs, matchCount)
		if p50 > p50Budget {
			t.Errorf("%s exceeded budget: p50=%v > %v", tc.name, p50, p50Budget)
		}
	}
}

func BenchmarkSearchClips10k(b *testing.B) {
	ctx := context.Background()
	store := seed10kStore(b)
	cases := perfCases()

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			warmup, err := store.SearchClips(ctx, tc.query)
			if err != nil {
				b.Fatalf("warmup failed: %v", err)
			}
			if len(warmup) == 0 {
				b.Fatalf("warmup returned 0 matches")
			}

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				results, err := store.SearchClips(ctx, tc.query)
				if err != nil {
					b.Fatalf("SearchClips failed: %v", err)
				}
				if len(results) == 0 {
					b.Fatalf("SearchClips returned 0 matches")
				}
			}
		})
	}
}
