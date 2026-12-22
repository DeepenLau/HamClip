package i18n

import (
	"strings"
	"testing"
)

func TestCatalogKeyParityAndNonEmpty(t *testing.T) {
	en := catalog[LangEn]
	zh := catalog[LangZhHans]

	if len(en) == 0 {
		t.Fatal("en catalog is empty")
	}
	if len(zh) == 0 {
		t.Fatal("zh-Hans catalog is empty")
	}

	for key, val := range en {
		if strings.TrimSpace(val) == "" {
			t.Errorf("en key %q has empty translation", key)
		}
		zhVal, ok := zh[key]
		if !ok {
			t.Errorf("zh-Hans missing key %q", key)
			continue
		}
		if strings.TrimSpace(zhVal) == "" {
			t.Errorf("zh-Hans key %q has empty translation", key)
		}
		if countFormatVerbs(val) != countFormatVerbs(zhVal) {
			t.Errorf("format verb count mismatch for %q: en=%q (%d), zh=%q (%d)",
				key, val, countFormatVerbs(val), zhVal, countFormatVerbs(zhVal))
		}
	}

	for key := range zh {
		if _, ok := en[key]; !ok {
			t.Errorf("en missing key %q present in zh-Hans", key)
		}
	}
}

func countFormatVerbs(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		if i+1 < len(s) {
			n++
			i++
		}
	}
	return n
}

func TestResolveEdgeCases(t *testing.T) {
	cases := []struct {
		name         string
		choice       string
		systemLocale string
		want         Lang
	}{
		{name: "explicit zh-Hans overrides en system", choice: "zh-Hans", systemLocale: "en-US", want: LangZhHans},
		{name: "explicit en overrides zh system", choice: "en", systemLocale: "zh-Hans-CN", want: LangEn},
		{name: "explicit zh uppercase trimmed", choice: "  ZH-CN ", systemLocale: "en", want: LangZhHans},
		{name: "auto with zh-Hans system", choice: "auto", systemLocale: "zh-Hans", want: LangZhHans},
		{name: "auto with zh_CN underscore", choice: "auto", systemLocale: "zh_CN", want: LangZhHans},
		{name: "auto with zh bare", choice: "auto", systemLocale: "zh", want: LangZhHans},
		{name: "auto with en-GB system", choice: "auto", systemLocale: "en-GB", want: LangEn},
		{name: "auto with unsupported system falls back to en", choice: "auto", systemLocale: "ja-JP", want: LangEn},
		{name: "empty choice empty system falls back to en", choice: "", systemLocale: "", want: LangEn},
		{name: "unrecognized choice inspects system", choice: "fr", systemLocale: "zh-Hant", want: LangZhHans},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Resolve(tc.choice, tc.systemLocale); got != tc.want {
				t.Fatalf("Resolve(%q, %q) = %q, want %q", tc.choice, tc.systemLocale, got, tc.want)
			}
		})
	}
}

func TestTranslateAndFallback(t *testing.T) {
	if got := T(LangEn, KeyClipboardHistory); got != "Clipboard History" {
		t.Fatalf("T(en, KeyClipboardHistory) = %q", got)
	}
	if got := T(LangZhHans, KeyClipboardHistory); got != "剪贴板历史" {
		t.Fatalf("T(zh-Hans, KeyClipboardHistory) = %q", got)
	}
	if got := Tf(LangZhHans, KeyFilterCount, 3); got != "筛选 · 3" {
		t.Fatalf("Tf(zh-Hans, KeyFilterCount, 3) = %q", got)
	}
	if got := T(Lang("unknown"), KeyClipboardHistory); got != "Clipboard History" {
		t.Fatalf("unknown lang fallback = %q, want English fallback", got)
	}
	if got := T(LangEn, Key("nonexistent.key")); got != "nonexistent.key" {
		t.Fatalf("missing key fallback = %q", got)
	}
}
