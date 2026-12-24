package domain

import (
	"strings"
	"unicode"
)

type SearchFilters struct {
	Kinds        []ClipKind
	SourceAppIDs []AppID
	PinboardID   *PinboardID
	// ItemIDs limits the search to these items, when set.
	ItemIDs     []ClipItemID
	OnlyHistory bool
	// Unlocked lets the search find clips in locked pinboards.
	Unlocked bool
	FromMs   *int64
	ToMs     *int64
	Limit    int
	Offset   int
}

type SearchQuery struct {
	RawText string
	Filters SearchFilters
}

func IndexText(s string) string {
	var tokens []string
	var wordBuf strings.Builder
	var cjkRun []rune

	flushWord := func() {
		if wordBuf.Len() == 0 {
			return
		}
		tokens = append(tokens, wordBuf.String())
		wordBuf.Reset()
	}

	flushCJK := func() {
		if len(cjkRun) == 0 {
			return
		}
		for _, r := range cjkRun {
			tokens = append(tokens, string(r))
		}
		for i := 0; i+1 < len(cjkRun); i++ {
			tokens = append(tokens, string(cjkRun[i:i+2]))
		}
		cjkRun = cjkRun[:0]
	}

	for _, r := range s {
		switch {
		case isCJKRune(r):
			flushWord()
			cjkRun = append(cjkRun, r)
		case unicode.IsSpace(r):
			flushWord()
			flushCJK()
		default:
			flushCJK()
			wordBuf.WriteRune(r)
		}
	}
	flushWord()
	flushCJK()

	return strings.Join(tokens, " ")
}

func BuildFTSQuery(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	var clauses []string
	seen := make(map[string]struct{})
	addClause := func(clause string) {
		if _, ok := seen[clause]; ok {
			return
		}
		seen[clause] = struct{}{}
		clauses = append(clauses, clause)
	}

	var wordBuf strings.Builder
	wordHasAlphaNum := false
	var cjkRun []rune

	flushWord := func() {
		if wordBuf.Len() == 0 {
			return
		}
		if wordHasAlphaNum {
			addClause(quoteFTSTerm(wordBuf.String()) + "*")
		}
		wordBuf.Reset()
		wordHasAlphaNum = false
	}

	flushCJK := func() {
		if len(cjkRun) == 0 {
			return
		}
		if len(cjkRun) == 1 {
			addClause(quoteFTSTerm(string(cjkRun[0])))
		} else {
			for i := 0; i+1 < len(cjkRun); i++ {
				addClause(quoteFTSTerm(string(cjkRun[i : i+2])))
			}
		}
		cjkRun = cjkRun[:0]
	}

	for _, r := range trimmed {
		switch {
		case isCJKRune(r):
			flushWord()
			cjkRun = append(cjkRun, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			wordBuf.WriteRune(r)
			wordHasAlphaNum = true
		case unicode.IsMark(r):
			if wordBuf.Len() > 0 {
				wordBuf.WriteRune(r)
			}
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()

	return strings.Join(clauses, " AND ")
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func quoteFTSTerm(term string) string {
	return `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
}
