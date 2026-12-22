package domain

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	AppleColorFormat = "com.apple.cocoa.pasteboard.color"
)

type ClipboardProbe struct {
	Formats     []string
	Text        string
	HTML        string
	RTF         []byte
	ImageBytes  []byte
	ImageFormat string
	ImageWidth  int
	ImageHeight int
	Files       []string
	URIList     []string
	AppleColor  *ColorMeta
}

type ClassifiedClip struct {
	Kind        ClipKind
	PlainText   string
	Metadata    ClipMetadata
	ContentHash BlobHash
	Valid       bool
}

func Classify(probe ClipboardProbe) ClassifiedClip {
	if color, ok := classifyColor(probe); ok {
		plain := strings.TrimSpace(probe.Text)
		if plain == "" {
			plain = color.Hex
		}
		return ClassifiedClip{
			Kind:        KindColor,
			PlainText:   plain,
			Metadata:    ClipMetadata{Color: &color},
			ContentHash: hashClassified(KindColor, []byte(color.Hex)),
			Valid:       true,
		}
	}

	if paths := extractLocalFilePaths(probe); len(paths) > 0 {
		plain := strings.Join(paths, "\n")
		meta := &FileMeta{
			Paths:       paths,
			PrimaryName: pathBaseName(paths[0]),
		}
		return ClassifiedClip{
			Kind:        KindFile,
			PlainText:   plain,
			Metadata:    ClipMetadata{File: meta},
			ContentHash: hashClassified(KindFile, []byte(strings.Join(paths, "\x00"))),
			Valid:       true,
		}
	}

	if imgMeta, hash, ok := classifyImage(probe); ok {
		return ClassifiedClip{
			Kind:        KindImage,
			PlainText:   "",
			Metadata:    ClipMetadata{Image: &imgMeta},
			ContentHash: hash,
			Valid:       true,
		}
	}

	if link, ok := classifyLink(probe); ok {
		return ClassifiedClip{
			Kind:        KindLink,
			PlainText:   link.URL,
			Metadata:    ClipMetadata{Link: &link},
			ContentHash: hashClassified(KindLink, []byte(link.URL)),
			Valid:       true,
		}
	}

	if richClip, ok := classifyRichText(probe); ok {
		return richClip
	}

	if plain := ClassifyPlainText(probe.Text); plain.Valid {
		return plain
	}

	return ClassifiedClip{}
}

func ClassifyPlainText(text string) ClassifiedClip {
	if strings.TrimSpace(text) == "" {
		return ClassifiedClip{}
	}
	return ClassifiedClip{
		Kind:      KindText,
		PlainText: text,
		Metadata: ClipMetadata{
			Text: &TextMeta{
				CharCount: utf8.RuneCountInString(text),
				LineCount: countLines(text),
			},
		},
		ContentHash: hashClassified(KindText, []byte(text)),
		Valid:       true,
	}
}

func ParseColorString(raw string) (ColorMeta, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return ColorMeta{}, false
	}

	if strings.HasPrefix(trimmed, "#") {
		return parseHexColor(trimmed)
	}

	openIdx := strings.IndexByte(trimmed, '(')
	if openIdx <= 0 || trimmed[len(trimmed)-1] != ')' {
		return ColorMeta{}, false
	}

	fn := strings.ToLower(strings.TrimSpace(trimmed[:openIdx]))
	body := trimmed[openIdx+1 : len(trimmed)-1]
	parts := strings.Split(body, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}

	switch fn {
	case "rgb":
		if len(parts) != 3 {
			return ColorMeta{}, false
		}
		return parseRGBParts(parts, false)
	case "rgba":
		if len(parts) != 4 {
			return ColorMeta{}, false
		}
		return parseRGBParts(parts, true)
	case "hsl":
		if len(parts) != 3 {
			return ColorMeta{}, false
		}
		return parseHSLParts(parts, false)
	case "hsla":
		if len(parts) != 4 {
			return ColorMeta{}, false
		}
		return parseHSLParts(parts, true)
	default:
		return ColorMeta{}, false
	}
}

func StripHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(raw))

	i := 0
	n := len(raw)
	for i < n {
		if raw[i] != '<' {
			b.WriteByte(raw[i])
			i++
			continue
		}

		if strings.HasPrefix(raw[i:], "<!--") {
			end := strings.Index(raw[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}

		end := findTagEnd(raw, i+1)
		if end < 0 {
			break
		}

		tagContent := strings.TrimSpace(raw[i+1 : end])
		tagName, closing := parseHTMLTagName(tagContent)
		if !closing && (tagName == "script" || tagName == "style" || tagName == "head") {
			closeIdx := findClosingTag(raw, end+1, tagName)
			if closeIdx < 0 {
				break
			}
			i = closeIdx
			continue
		}

		if isBlockBreakTag(tagName, closing) {
			b.WriteByte('\n')
		}
		i = end + 1
	}

	decoded := html.UnescapeString(b.String())
	return normalizeExtractedText(decoded)
}

func classifyColor(probe ClipboardProbe) (ColorMeta, bool) {
	if probe.AppleColor != nil {
		return normalizeColorMeta(*probe.AppleColor)
	}
	return ParseColorString(probe.Text)
}

func normalizeColorMeta(c ColorMeta) (ColorMeta, bool) {
	if c.Hex != "" && c.Red == 0 && c.Green == 0 && c.Blue == 0 && c.Alpha == 0 {
		if parsed, ok := ParseColorString(c.Hex); ok {
			return parsed, true
		}
	}
	if !isFinite(c.Red) || !isFinite(c.Green) || !isFinite(c.Blue) || !isFinite(c.Alpha) {
		return ColorMeta{}, false
	}
	r := clampUnit(c.Red)
	g := clampUnit(c.Green)
	b := clampUnit(c.Blue)
	a := clampUnit(c.Alpha)
	return buildColorMeta(r, g, b, a), true
}

func parseHexColor(s string) (ColorMeta, bool) {
	hexDigits := s[1:]
	switch len(hexDigits) {
	case 3:
		r, ok1 := parseHexNibble(hexDigits[0])
		g, ok2 := parseHexNibble(hexDigits[1])
		b, ok3 := parseHexNibble(hexDigits[2])
		if !ok1 || !ok2 || !ok3 {
			return ColorMeta{}, false
		}
		return buildColorMetaBytes(r*17, g*17, b*17, 255), true
	case 6:
		r, ok1 := parseHexByte(hexDigits[0:2])
		g, ok2 := parseHexByte(hexDigits[2:4])
		b, ok3 := parseHexByte(hexDigits[4:6])
		if !ok1 || !ok2 || !ok3 {
			return ColorMeta{}, false
		}
		return buildColorMetaBytes(r, g, b, 255), true
	case 8:
		r, ok1 := parseHexByte(hexDigits[0:2])
		g, ok2 := parseHexByte(hexDigits[2:4])
		b, ok3 := parseHexByte(hexDigits[4:6])
		a, ok4 := parseHexByte(hexDigits[6:8])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return ColorMeta{}, false
		}
		return buildColorMetaBytes(r, g, b, a), true
	default:
		return ColorMeta{}, false
	}
}

func parseHexNibble(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseHexByte(s string) (uint8, bool) {
	hi, ok1 := parseHexNibble(s[0])
	lo, ok2 := parseHexNibble(s[1])
	if !ok1 || !ok2 {
		return 0, false
	}
	return (hi << 4) | lo, true
}

func parseRGBParts(parts []string, withAlpha bool) (ColorMeta, bool) {
	r, ok1 := parseRGBChannel(parts[0])
	g, ok2 := parseRGBChannel(parts[1])
	b, ok3 := parseRGBChannel(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return ColorMeta{}, false
	}
	a := 1.0
	if withAlpha {
		var ok4 bool
		a, ok4 = parseAlphaChannel(parts[3])
		if !ok4 {
			return ColorMeta{}, false
		}
	}
	return buildColorMeta(r, g, b, a), true
}

func parseRGBChannel(raw string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	if strings.HasSuffix(raw, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
		if err != nil || !isFinite(v) || v < 0 || v > 100 {
			return 0, false
		}
		return v / 100.0, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || !isFinite(v) || v < 0 || v > 255 {
		return 0, false
	}
	return v / 255.0, true
}

func parseAlphaChannel(raw string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	if strings.HasSuffix(raw, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
		if err != nil || !isFinite(v) || v < 0 || v > 100 {
			return 0, false
		}
		return v / 100.0, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || !isFinite(v) || v < 0 || v > 1 {
		return 0, false
	}
	return v, true
}

func parseHSLParts(parts []string, withAlpha bool) (ColorMeta, bool) {
	hRaw := strings.TrimSuffix(strings.ToLower(parts[0]), "deg")
	h, err := strconv.ParseFloat(strings.TrimSpace(hRaw), 64)
	if err != nil || !isFinite(h) {
		return ColorMeta{}, false
	}
	s, okS := parsePercentUnit(parts[1])
	l, okL := parsePercentUnit(parts[2])
	if !okS || !okL {
		return ColorMeta{}, false
	}
	a := 1.0
	if withAlpha {
		var okA bool
		a, okA = parseAlphaChannel(parts[3])
		if !okA {
			return ColorMeta{}, false
		}
	}

	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2

	var r1, g1, b1 float64
	switch {
	case h < 60:
		r1, g1, b1 = c, x, 0
	case h < 120:
		r1, g1, b1 = x, c, 0
	case h < 180:
		r1, g1, b1 = 0, c, x
	case h < 240:
		r1, g1, b1 = 0, x, c
	case h < 300:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return buildColorMeta(clampUnit(r1+m), clampUnit(g1+m), clampUnit(b1+m), a), true
}

func parsePercentUnit(raw string) (float64, bool) {
	if !strings.HasSuffix(raw, "%") {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(raw, "%")), 64)
	if err != nil || !isFinite(v) || v < 0 || v > 100 {
		return 0, false
	}
	return v / 100.0, true
}

func buildColorMetaBytes(r, g, b, a uint8) ColorMeta {
	return ColorMeta{
		Hex:   formatColorHex(r, g, b, a),
		Red:   float64(r) / 255.0,
		Green: float64(g) / 255.0,
		Blue:  float64(b) / 255.0,
		Alpha: float64(a) / 255.0,
	}
}

func buildColorMeta(r, g, b, a float64) ColorMeta {
	rb := uint8(math.Round(clampUnit(r) * 255))
	gb := uint8(math.Round(clampUnit(g) * 255))
	bb := uint8(math.Round(clampUnit(b) * 255))
	ab := uint8(math.Round(clampUnit(a) * 255))
	return ColorMeta{
		Hex:   formatColorHex(rb, gb, bb, ab),
		Red:   clampUnit(r),
		Green: clampUnit(g),
		Blue:  clampUnit(b),
		Alpha: clampUnit(a),
	}
}

func formatColorHex(r, g, b, a uint8) string {
	if a == 255 {
		return fmt.Sprintf("#%02X%02X%02X", r, g, b)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", r, g, b, a)
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func extractLocalFilePaths(probe ClipboardProbe) []string {
	seen := make(map[string]struct{}, len(probe.Files)+len(probe.URIList))
	paths := make([]string, 0, len(probe.Files)+len(probe.URIList))

	add := func(cleaned string) {
		if cleaned == "" {
			return
		}
		if _, dup := seen[cleaned]; dup {
			return
		}
		seen[cleaned] = struct{}{}
		paths = append(paths, cleaned)
	}

	for _, raw := range probe.Files {
		add(cleanFilePath(raw))
	}
	for _, raw := range probe.URIList {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if p, ok := parseFileURI(trimmed); ok {
			add(cleanFilePath(p))
		}
	}
	return paths
}

func parseFileURI(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		unc := `\\` + u.Host + strings.ReplaceAll(u.Path, "/", `\`)
		return unc, true
	}
	p := u.Path
	if p == "" {
		return "", false
	}
	if len(p) >= 3 && p[0] == '/' && isASCIILetter(p[1]) && p[2] == ':' {
		p = p[1:]
	}
	return p, true
}

func cleanFilePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		p, ok := parseFileURI(trimmed)
		if !ok {
			return ""
		}
		trimmed = p
	}

	if strings.HasPrefix(trimmed, `\\`) {
		rest := strings.TrimPrefix(trimmed, `\\`)
		cleaned := path.Clean("/" + strings.ReplaceAll(rest, `\`, "/"))
		cleaned = strings.TrimPrefix(cleaned, "/")
		if cleaned == "" || cleaned == "." {
			return ""
		}
		return `\\` + strings.ReplaceAll(cleaned, "/", `\`)
	}

	if len(trimmed) >= 2 && isASCIILetter(trimmed[0]) && trimmed[1] == ':' {
		useBackslash := strings.Contains(trimmed, `\`) && !strings.Contains(trimmed, "/")
		drive := strings.ToUpper(trimmed[:2])
		rest := strings.ReplaceAll(trimmed[2:], `\`, "/")
		if rest == "" {
			if useBackslash {
				return drive + `\`
			}
			return drive + "/"
		}
		cleaned := path.Clean(rest)
		if !strings.HasPrefix(cleaned, "/") {
			cleaned = "/" + cleaned
		}
		if useBackslash {
			return drive + strings.ReplaceAll(cleaned, "/", `\`)
		}
		return drive + cleaned
	}

	cleaned := path.Clean(trimmed)
	if cleaned == "." {
		return ""
	}
	return cleaned
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func classifyImage(probe ClipboardProbe) (ImageMeta, BlobHash, bool) {
	if len(probe.ImageBytes) == 0 && strings.TrimSpace(probe.ImageFormat) == "" && !hasAnyImageFormat(probe.Formats) {
		return ImageMeta{}, "", false
	}

	width := probe.ImageWidth
	height := probe.ImageHeight
	if width == 0 && height == 0 && len(probe.ImageBytes) > 0 {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(probe.ImageBytes)); err == nil {
			width = cfg.Width
			height = cfg.Height
		}
	}

	formatLabel := normalizeImageFormat(probe.ImageFormat, probe.Formats, probe.ImageBytes)
	meta := ImageMeta{
		PixelWidth:  width,
		PixelHeight: height,
		ByteSize:    len(probe.ImageBytes),
		FormatLabel: formatLabel,
	}

	var hash BlobHash
	if len(probe.ImageBytes) > 0 {
		hash = hashClassified(KindImage, probe.ImageBytes)
	} else {
		hash = hashClassified(KindImage, []byte(fmt.Sprintf("meta\x00%s\x00%dx%d", formatLabel, width, height)))
	}
	return meta, hash, true
}

func hasAnyImageFormat(formats []string) bool {
	for _, f := range formats {
		if imageFormatLabel(f) != "" {
			return true
		}
	}
	return false
}

func normalizeImageFormat(explicit string, formats []string, data []byte) string {
	if label := imageFormatLabel(explicit); label != "" {
		return label
	}
	for _, f := range formats {
		if label := imageFormatLabel(f); label != "" {
			return label
		}
	}
	if label := sniffImageFormat(data); label != "" {
		return label
	}
	return "IMAGE"
}

func imageFormatLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "image/png", "public.png", "png":
		return "PNG"
	case "image/jpeg", "image/jpg", "public.jpeg", "jpeg", "jpg":
		return "JPEG"
	case "image/tiff", "public.tiff", "tiff", "tif":
		return "TIFF"
	case "image/gif", "com.compuserve.gif", "gif":
		return "GIF"
	case "image/webp", "org.webmproject.webp", "webp":
		return "WEBP"
	case "image/bmp", "com.microsoft.bmp", "cf_dib", "cf_dibv5", "cf_bitmap", "bmp":
		return "BMP"
	case "public.image":
		return "IMAGE"
	default:
		return ""
	}
}

func sniffImageFormat(data []byte) string {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "PNG"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "JPEG"
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return "GIF"
	case len(data) >= 4 && (bytes.Equal(data[:4], []byte{'I', 'I', '*', 0}) || bytes.Equal(data[:4], []byte{'M', 'M', 0, '*'})):
		return "TIFF"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "WEBP"
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return "BMP"
	default:
		return ""
	}
}

func classifyLink(probe ClipboardProbe) (LinkMeta, bool) {
	for _, raw := range probe.URIList {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if link, ok := parseHTTPURL(trimmed); ok {
			return link, true
		}
	}
	return parseHTTPURL(probe.Text)
}

func parseHTTPURL(raw string) (LinkMeta, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return LinkMeta{}, false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return LinkMeta{}, false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return LinkMeta{}, false
	}
	if u.Host == "" || u.Hostname() == "" {
		return LinkMeta{}, false
	}
	return LinkMeta{
		URL:  trimmed,
		Host: strings.ToLower(u.Host),
	}, true
}

func classifyRichText(probe ClipboardProbe) (ClassifiedClip, bool) {
	hasHTML := strings.TrimSpace(probe.HTML) != "" || hasAnyHTMLFormat(probe.Formats)
	hasRTF := len(probe.RTF) > 0 || hasAnyRTFFormat(probe.Formats)
	if !hasHTML && !hasRTF {
		return ClassifiedClip{}, false
	}

	plain := probe.Text
	if strings.TrimSpace(plain) == "" {
		switch {
		case strings.TrimSpace(probe.HTML) != "":
			plain = StripHTML(probe.HTML)
		case len(probe.RTF) > 0:
			plain = stripRTF(probe.RTF)
		}
	}
	if strings.TrimSpace(plain) == "" {
		return ClassifiedClip{}, false
	}

	formatLabel := "RTF"
	if hasHTML {
		formatLabel = "HTML"
	}

	var buf bytes.Buffer
	appendLengthPrefixed(&buf, []byte(plain))
	appendLengthPrefixed(&buf, []byte(probe.HTML))
	appendLengthPrefixed(&buf, probe.RTF)

	return ClassifiedClip{
		Kind:      KindRichText,
		PlainText: plain,
		Metadata: ClipMetadata{
			RichText: &RichTextMeta{
				CharCount:   utf8.RuneCountInString(plain),
				LineCount:   countLines(plain),
				FormatLabel: formatLabel,
			},
		},
		ContentHash: hashClassified(KindRichText, buf.Bytes()),
		Valid:       true,
	}, true
}

func hasAnyHTMLFormat(formats []string) bool {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "text/html", "public.html", "html format":
			return true
		}
	}
	return false
}

func hasAnyRTFFormat(formats []string) bool {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "text/rtf", "public.rtf", "rich text format", "application/rtf":
			return true
		}
	}
	return false
}

func hasFormat(formats []string, target string) bool {
	for _, f := range formats {
		if strings.EqualFold(strings.TrimSpace(f), target) {
			return true
		}
	}
	return false
}

func hashClassified(kind ClipKind, payload []byte) BlobHash {
	buf := make([]byte, 0, len(kind)+1+len(payload))
	buf = append(buf, kind...)
	buf = append(buf, 0)
	buf = append(buf, payload...)
	return HashBytes(buf)
}

func appendLengthPrefixed(buf *bytes.Buffer, data []byte) {
	var lenBuf [8]byte
	binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(data)))
	buf.Write(lenBuf[:])
	buf.Write(data)
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	return strings.Count(normalized, "\n") + 1
}

func findTagEnd(s string, start int) int {
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

func parseHTMLTagName(content string) (string, bool) {
	s := strings.TrimSpace(content)
	if s == "" {
		return "", false
	}
	closing := false
	if s[0] == '/' {
		closing = true
		s = strings.TrimSpace(s[1:])
	}
	end := 0
	for end < len(s) && (isASCIILetter(s[end]) || (s[end] >= '0' && s[end] <= '9')) {
		end++
	}
	return strings.ToLower(s[:end]), closing
}

func findClosingTag(raw string, start int, tagName string) int {
	lower := strings.ToLower(raw[start:])
	needle := "</" + tagName
	searchOffset := 0
	for {
		idx := strings.Index(lower[searchOffset:], needle)
		if idx < 0 {
			return -1
		}
		abs := start + searchOffset + idx
		after := abs + len(needle)
		if after < len(raw) && (raw[after] == '>' || raw[after] == ' ' || raw[after] == '\t' || raw[after] == '\r' || raw[after] == '\n') {
			end := strings.IndexByte(raw[after:], '>')
			if end < 0 {
				return -1
			}
			return after + end + 1
		}
		searchOffset += idx + len(needle)
	}
}

func isBlockBreakTag(tagName string, closing bool) bool {
	if tagName == "br" || tagName == "hr" {
		return true
	}
	if !closing {
		return false
	}
	switch tagName {
	case "p", "div", "li", "tr", "blockquote", "pre", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

func stripRTF(raw []byte) string {
	type rtfGroup struct {
		uc     int
		ignore bool
	}

	stack := []rtfGroup{{uc: 1, ignore: false}}
	var out strings.Builder
	skipChars := 0

	i := 0
	n := len(raw)
	for i < n {
		c := raw[i]
		switch c {
		case '{':
			top := stack[len(stack)-1]
			stack = append(stack, top)
			i++
		case '}':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
		case '\r', '\n':
			i++
		case '\\':
			i++
			if i >= n {
				break
			}
			next := raw[i]
			switch next {
			case '\\', '{', '}':
				if !stack[len(stack)-1].ignore {
					if skipChars > 0 {
						skipChars--
					} else {
						out.WriteByte(next)
					}
				}
				i++
			case '*':
				stack[len(stack)-1].ignore = true
				i++
			case '~':
				if !stack[len(stack)-1].ignore {
					out.WriteByte(' ')
				}
				i++
			case '_', '-':
				if !stack[len(stack)-1].ignore {
					out.WriteByte('-')
				}
				i++
			case '\r', '\n':
				if !stack[len(stack)-1].ignore {
					out.WriteByte('\n')
				}
				i++
			case '\'':
				if i+2 < n {
					if b, ok := parseHexByte(string(raw[i+1 : i+3])); ok {
						if !stack[len(stack)-1].ignore {
							if skipChars > 0 {
								skipChars--
							} else {
								out.WriteRune(rune(b))
							}
						}
						i += 3
						continue
					}
				}
				i++
			default:
				if !isASCIILetter(next) {
					i++
					continue
				}
				wordStart := i
				for i < n && isASCIILetter(raw[i]) {
					i++
				}
				word := string(raw[wordStart:i])

				numStart := i
				if i < n && raw[i] == '-' {
					i++
				}
				for i < n && raw[i] >= '0' && raw[i] <= '9' {
					i++
				}
				hasNum := i > numStart && !(i == numStart+1 && raw[numStart] == '-')
				numVal := 0
				if hasNum {
					numVal, _ = strconv.Atoi(string(raw[numStart:i]))
				}
				if i < n && raw[i] == ' ' {
					i++
				}

				switch word {
				case "fonttbl", "colortbl", "stylesheet", "info", "pict", "object", "header", "footer", "headerl", "headerr", "headerf", "footerl", "footerr", "footerf", "listtable", "listoverridetable":
					stack[len(stack)-1].ignore = true
				case "uc":
					if hasNum && numVal >= 0 {
						stack[len(stack)-1].uc = numVal
					}
				case "u":
					if hasNum && !stack[len(stack)-1].ignore {
						code := numVal
						if code < 0 {
							code += 65536
						}
						out.WriteRune(rune(code))
						skipChars = stack[len(stack)-1].uc
					}
				case "par", "line":
					if !stack[len(stack)-1].ignore {
						out.WriteByte('\n')
					}
				case "tab":
					if !stack[len(stack)-1].ignore {
						out.WriteByte('\t')
					}
				}
			}
		default:
			if !stack[len(stack)-1].ignore {
				if skipChars > 0 {
					skipChars--
				} else {
					out.WriteByte(c)
				}
			}
			i++
		}
	}

	return normalizeExtractedText(out.String())
}

func normalizeExtractedText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return strings.Join(cleaned, "\n")
}
