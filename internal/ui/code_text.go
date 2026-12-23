package ui

import (
	"regexp"
	"strings"
	"unicode"
)

// Symbols prose practically never uses.
var codeSymbols = []string{
	":=", "=>", "->", "===", "!==", "&&", "||", "::", "+=", "-=",
	"/>", "</", "();", ");", "};", "{}", "$(", "${", "#!/", "#include",
	"!=", "<=", ">=",
}

// Words that only mean code next to one of the symbols above.
var codeWords = []string{
	"func ", "function ", "class ", "def ", "return", "const ", "let ",
	"var ", "import ", "public ", "private ", "static ", "null", "true",
	"false", "self.", "this.",
}

var envAssignment = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)

var shellCommands = map[string]bool{
	"git": true, "npm": true, "pnpm": true, "yarn": true, "go": true,
	"cargo": true, "docker": true, "kubectl": true, "brew": true,
	"curl": true, "wget": true, "ssh": true, "scp": true, "sudo": true,
	"make": true, "python": true, "python3": true, "node": true,
	"pip": true, "pip3": true, "apt": true, "systemctl": true,
	"rsync": true, "cd": true, "ls": true, "mkdir": true, "rm": true,
	"cp": true, "mv": true, "tar": true, "chmod": true, "grep": true,
	"export": true, "source": true, "open": true,
}

// looksLikeCode reports whether a clip's preview reads as source code, a
// shell command or JSON, so the card draws it in a monospace font. It is
// deliberately conservative: prose, lists, addresses and bare URLs are
// not code.
func looksLikeCode(preview string) bool {
	s := strings.TrimSpace(preview)
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return false
		}
	}

	lines := strings.Split(s, "\n")
	first := strings.TrimSpace(lines[0])
	lower := strings.ToLower(first)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "www.") {
		return false
	}

	if strings.HasPrefix(s, "#!") {
		return true
	}

	// JSON, or a JavaScript or Go literal.
	if (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") && strings.ContainsAny(s, "{\":")) {
		return true
	}

	if isShellCommand(first) {
		return true
	}

	symbols := countPresent(s, codeSymbols)
	if symbols >= 2 {
		return true
	}
	return symbols == 1 && (countPresent(s, codeWords) >= 1 || isIndentedBlock(lines))
}

func countPresent(s string, needles []string) int {
	n := 0
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			n++
		}
	}
	return n
}

func isIndentedBlock(lines []string) bool {
	if len(lines) < 2 {
		return false
	}
	for _, line := range lines[1:] {
		if strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "  ") {
			return true
		}
	}
	return false
}

// isShellCommand reports whether one line is a command: a known program
// followed by a flag, a path or a variable, so that "go to the store"
// and "make it happen" stay prose.
func isShellCommand(line string) bool {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "$"), ">"))
	fields := strings.Fields(line)
	for len(fields) > 0 && envAssignment.MatchString(fields[0]) {
		fields = fields[1:]
	}
	if len(fields) < 2 || !shellCommands[fields[0]] {
		return false
	}
	last := fields[len(fields)-1]
	if (strings.HasSuffix(last, ".") && !strings.Contains(last, "/")) || strings.HasSuffix(line, "?") || strings.HasSuffix(line, "!") {
		return false
	}
	for _, f := range fields[1:] {
		if len(f) > 1 && strings.HasPrefix(f, "-") {
			return true
		}
		if strings.ContainsAny(f, "/=$|*") {
			return true
		}
	}
	return false
}
