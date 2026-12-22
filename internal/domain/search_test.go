package domain

import "testing"

func TestIndexText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty and whitespace only",
			input: "  \t\r\n ",
			want:  "",
		},
		{
			name:  "ascii words stay intact",
			input: "OpenPaste sqlite FTS5 #1F6FEB",
			want:  "OpenPaste sqlite FTS5 #1F6FEB",
		},
		{
			name:  "single CJK rune",
			input: "剪",
			want:  "剪",
		},
		{
			name:  "two CJK runes emit unigrams and bigram",
			input: "剪贴",
			want:  "剪 贴 剪贴",
		},
		{
			name:  "four CJK runes emit unigrams and adjacent bigrams",
			input: "剪贴板管",
			want:  "剪 贴 板 管 剪贴 贴板 板管",
		},
		{
			name:  "mixed English and Chinese without spaces",
			input: "OpenPaste剪贴板v2",
			want:  "OpenPaste 剪 贴 板 剪贴 贴板 v2",
		},
		{
			name:  "Japanese Hiragana Katakana and Kanji run",
			input: "日本語テスト",
			want:  "日 本 語 テ ス ト 日本 本語 語テ テス スト",
		},
		{
			name:  "Korean Hangul run",
			input: "클립보드",
			want:  "클 립 보 드 클립 립보 보드",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IndexText(tt.input)
			if got != tt.want {
				t.Fatalf("IndexText(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestBuildFTSQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty query",
			input: "",
			want:  "",
		},
		{
			name:  "whitespace only query",
			input: "   \t\n  ",
			want:  "",
		},
		{
			name:  "punctuation and FTS operators only returns empty",
			input: `"" --- *** () : ^ +++ ###`,
			want:  "",
		},
		{
			name:  "single English token gets quoted prefix wildcard",
			input: "sqlite",
			want:  `"sqlite"*`,
		},
		{
			name:  "1-char CJK emits quoted single char",
			input: "剪",
			want:  `"剪"`,
		},
		{
			name:  "2-char CJK emits quoted bigram",
			input: "剪贴",
			want:  `"剪贴"`,
		},
		{
			name:  "4-char CJK emits adjacent bigrams joined by AND",
			input: "剪贴板管",
			want:  `"剪贴" AND "贴板" AND "板管"`,
		},
		{
			name:  "mixed Chinese and English",
			input: "OpenPaste 剪贴板v2",
			want:  `"OpenPaste"* AND "剪贴" AND "贴板" AND "v2"*`,
		},
		{
			name:  "FTS5 operators and special punctuation are neutralized",
			input: `"foo" -bar (a OR NOT b) c++ #1F6FEB`,
			want:  `"foo"* AND "bar"* AND "a"* AND "OR"* AND "NOT"* AND "b"* AND "c"* AND "1F6FEB"*`,
		},
		{
			name:  "NEAR column filter and caret operators are neutralized",
			input: `NEAR/3 title:hello ^world`,
			want:  `"NEAR"* AND "3"* AND "title"* AND "hello"* AND "world"*`,
		},
		{
			name:  "Japanese and Korean queries emit bigrams",
			input: "日本語 클립보드",
			want:  `"日本" AND "本語" AND "클립" AND "립보" AND "보드"`,
		},
		{
			name:  "combining diacritic stays attached to base letter",
			input: "cafe\u0301",
			want:  "\"cafe\u0301\"*",
		},
		{
			name:  "repeated tokens are deduplicated",
			input: "foo foo 哈哈哈哈",
			want:  `"foo"* AND "哈哈"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildFTSQuery(tt.input)
			if got != tt.want {
				t.Fatalf("BuildFTSQuery(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
