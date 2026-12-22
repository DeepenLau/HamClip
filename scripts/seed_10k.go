//go:build ignore

package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

func main() {
	var (
		dataDir string
		count   int
	)
	flag.StringVar(&dataDir, "data-dir", "", "target OpenPaste data directory")
	flag.IntVar(&count, "count", 10000, "number of clip items to seed")
	flag.Parse()

	if strings.TrimSpace(dataDir) == "" {
		fatalf("--data-dir is required")
	}
	if count <= 0 {
		fatalf("--count must be > 0, got %d", count)
	}

	start := time.Now()
	ctx := context.Background()

	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		fatalf("resolve data-dir: %v", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		fatalf("create data-dir: %v", err)
	}

	store, err := storage.Open(ctx, absDir)
	if err != nil {
		fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	nowMs := time.Now().UnixMilli()
	apps := []domain.SourceApp{
		{
			AppID:       "com.apple.Terminal",
			DisplayName: "Terminal",
			AppPath:     "/System/Applications/Utilities/Terminal.app",
			AccentHex:   "#2563EB",
			UpdatedAtMs: nowMs,
		},
		{
			AppID:       "com.microsoft.VSCode",
			DisplayName: "Visual Studio Code",
			AppPath:     "/Applications/Visual Studio Code.app",
			AccentHex:   "#007ACC",
			UpdatedAtMs: nowMs,
		},
		{
			AppID:       "com.apple.Safari",
			DisplayName: "Safari",
			AppPath:     "/Applications/Safari.app",
			AccentHex:   "#0EA5E9",
			UpdatedAtMs: nowMs,
		},
		{
			AppID:       "com.figma.Desktop",
			DisplayName: "Figma",
			AppPath:     "/Applications/Figma.app",
			AccentHex:   "#A259FF",
			UpdatedAtMs: nowMs,
		},
		{
			AppID:       "com.apple.Notes",
			DisplayName: "Notes",
			AppPath:     "/System/Applications/Notes.app",
			AccentHex:   "#EAB308",
			UpdatedAtMs: nowMs,
		},
	}

	for _, sa := range apps {
		if err := store.UpsertSourceApp(ctx, sa); err != nil {
			fatalf("UpsertSourceApp(%s): %v", sa.AppID, err)
		}
	}

	inputs := buildSeedInputs(apps, count, nowMs)
	insertedRows, err := store.BulkInsertClipItems(ctx, inputs)
	if err != nil {
		fatalf("BulkInsertClipItems: %v", err)
	}

	page, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{OnlyHistory: true, Limit: 200},
	})
	if err != nil {
		fatalf("verify SearchClips(history): %v", err)
	}
	if len(page) == 0 {
		fatalf("verify SearchClips(history) returned 0 rows")
	}

	cjkHits, err := store.SearchClips(ctx, domain.SearchQuery{
		RawText: "剪贴",
		Filters: domain.SearchFilters{OnlyHistory: true, Limit: 200},
	})
	if err != nil {
		fatalf("verify SearchClips(cjk): %v", err)
	}
	if len(cjkHits) == 0 {
		fatalf("verify SearchClips(cjk) returned 0 rows")
	}

	settingsStore, err := app.NewSettingsStore(absDir)
	if err != nil {
		fatalf("NewSettingsStore: %v", err)
	}
	if _, err := settingsStore.Update(func(s *app.Settings) {
		s.OnboardingCompleted = true
		s.FetchLinkPreviews = false
		s.AutoCheckUpdates = false
		s.Retention = app.RetentionForever
	}); err != nil {
		fatalf("settingsStore.Update: %v", err)
	}

	elapsed := time.Since(start)
	fmt.Printf(
		"seeded data_dir=%s clip_items=%d fts_rows=%d sample_page=%d cjk_hits=%d elapsed_ms=%.2f\n",
		absDir,
		insertedRows,
		insertedRows,
		len(page),
		len(cjkHits),
		float64(elapsed.Microseconds())/1000.0,
	)
}

func buildSeedInputs(apps []domain.SourceApp, count int, nowMs int64) []storage.UpsertClipInput {
	zhPhrases := []string{
		"桌面剪贴板管理器性能压测记录",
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
	palette := []struct {
		hex     string
		r, g, b float64
	}{
		{"#0EA5E9", 14.0 / 255.0, 165.0 / 255.0, 233.0 / 255.0},
		{"#10B981", 16.0 / 255.0, 185.0 / 255.0, 129.0 / 255.0},
		{"#F59E0B", 245.0 / 255.0, 158.0 / 255.0, 11.0 / 255.0},
		{"#EF4444", 239.0 / 255.0, 68.0 / 255.0, 68.0 / 255.0},
		{"#6366F1", 99.0 / 255.0, 102.0 / 255.0, 241.0 / 255.0},
		{"#EC4899", 236.0 / 255.0, 72.0 / 255.0, 153.0 / 255.0},
	}

	kindWheel := []domain.ClipKind{
		domain.KindText, domain.KindText, domain.KindText, domain.KindText, domain.KindText,
		domain.KindText, domain.KindText, domain.KindText, domain.KindText, domain.KindText,
		domain.KindLink, domain.KindLink, domain.KindLink, domain.KindLink,
		domain.KindRichText, domain.KindRichText, domain.KindRichText,
		domain.KindColor, domain.KindColor, domain.KindColor,
	}

	rng := rand.New(rand.NewSource(20261222))
	baseTs := nowMs - int64(count)*1000
	inputs := make([]storage.UpsertClipInput, 0, count)

	for i := 0; i < count; i++ {
		sa := apps[rng.Intn(len(apps))]
		kind := kindWheel[i%len(kindWheel)]
		zh := zhPhrases[rng.Intn(len(zhPhrases))]
		en := enPhrases[rng.Intn(len(enPhrases))]

		var (
			plain       string
			htmlPayload string
			meta        domain.ClipMetadata
			customTitle string
		)
		if i%30 == 0 {
			customTitle = fmt.Sprintf("常用片段-%05d", i)
		}

		switch kind {
		case domain.KindLink:
			rawURL := fmt.Sprintf("https://docs.openpaste.dev/items/%05d", i)
			plain = rawURL
			meta.Link = &domain.LinkMeta{
				URL:       rawURL,
				Host:      "docs.openpaste.dev",
				PageTitle: fmt.Sprintf("%s (%s #%05d)", zh, en, i),
			}
		case domain.KindColor:
			c := palette[i%len(palette)]
			plain = c.hex
			if customTitle == "" {
				customTitle = fmt.Sprintf("主题色-%05d %s", i, c.hex)
			}
			meta.Color = &domain.ColorMeta{
				Hex:   c.hex,
				Red:   c.r,
				Green: c.g,
				Blue:  c.b,
				Alpha: 1.0,
			}
		case domain.KindRichText:
			plain = fmt.Sprintf("[%05d] %s — %s\n富文本第二行预览", i, zh, en)
			htmlPayload = fmt.Sprintf("<p><strong>[%05d]</strong> %s — <em>%s</em></p>", i, zh, en)
			meta.RichText = &domain.RichTextMeta{
				CharCount:   len([]rune(plain)),
				LineCount:   2,
				FormatLabel: "HTML",
			}
		default:
			plain = fmt.Sprintf("[%05d] %s — %s", i, zh, en)
			meta.Text = &domain.TextMeta{
				CharCount: len([]rune(plain)),
				LineCount: 1,
			}
		}

		reps := make([]storage.RawRepresentation, 0, 2)
		if htmlPayload != "" {
			reps = append(reps, storage.RawRepresentation{Format: "text/html", Data: []byte(htmlPayload)})
		}
		reps = append(reps, storage.RawRepresentation{Format: "text/plain", Data: []byte(plain)})

		hashInput := fmt.Sprintf("%s|seed-%06d|%s", kind, i, plain)
		inputs = append(inputs, storage.UpsertClipInput{
			ContentHash:     domain.HashBytes([]byte(hashInput)),
			Kind:            kind,
			CustomTitle:     customTitle,
			PlainText:       plain,
			Metadata:        meta,
			SourceAppID:     sa.AppID,
			CreatedAtMs:     baseTs + int64(i)*1000,
			Representations: reps,
		})
	}
	return inputs
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "seed_10k: "+format+"\n", args...)
	os.Exit(1)
}
