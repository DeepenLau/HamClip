package domain

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func assertNear(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.4f, want %.4f (tol %.4f)", name, got, want, tol)
	}
}

func TestParseColorString(t *testing.T) {
	valid := []struct {
		raw     string
		wantHex string
		r, g, b float64
		a       float64
	}{
		{"#f0a", "#FF00AA", 1, 0, 170.0 / 255.0, 1},
		{"  #1f6feb  ", "#1F6FEB", 31.0 / 255.0, 111.0 / 255.0, 235.0 / 255.0, 1},
		{"#11223380", "#11223380", 17.0 / 255.0, 34.0 / 255.0, 51.0 / 255.0, 128.0 / 255.0},
		{"#112233ff", "#112233", 17.0 / 255.0, 34.0 / 255.0, 51.0 / 255.0, 1},
		{"rgb(255, 128, 0)", "#FF8000", 1, 128.0 / 255.0, 0, 1},
		{"RGB(100%, 0%, 50%)", "#FF0080", 1, 0, 0.5, 1},
		{"rgba(17, 34, 51, 0.5)", "#11223380", 17.0 / 255.0, 34.0 / 255.0, 51.0 / 255.0, 0.5},
		{"rgba(0, 255, 0, 100%)", "#00FF00", 0, 1, 0, 1},
		{"hsl(0, 100%, 50%)", "#FF0000", 1, 0, 0, 1},
		{"hsl(120deg, 100%, 50%)", "#00FF00", 0, 1, 0, 1},
		{"hsl(240, 100%, 50%)", "#0000FF", 0, 0, 1, 1},
		{"hsl(-120, 100%, 50%)", "#0000FF", 0, 0, 1, 1},
		{"hsla(180, 100%, 50%, 0.5)", "#00FFFF80", 0, 1, 1, 0.5},
	}

	for _, tt := range valid {
		t.Run(tt.raw, func(t *testing.T) {
			got, ok := ParseColorString(tt.raw)
			if !ok {
				t.Fatalf("ParseColorString(%q) ok = false, want true", tt.raw)
			}
			if got.Hex != tt.wantHex {
				t.Fatalf("Hex = %q, want %q", got.Hex, tt.wantHex)
			}
			assertNear(t, "Red", got.Red, tt.r, 0.005)
			assertNear(t, "Green", got.Green, tt.g, 0.005)
			assertNear(t, "Blue", got.Blue, tt.b, 0.005)
			assertNear(t, "Alpha", got.Alpha, tt.a, 0.005)
		})
	}

	invalid := []string{
		"",
		"   ",
		"#12",
		"#1234",
		"#12345",
		"#1234567",
		"#zzzzzz",
		"#ff0000\n#00ff00",
		"rgb(256, 0, 0)",
		"rgb(-1, 0, 0)",
		"rgb(1, 2)",
		"rgb(1, 2, 3, 1)",
		"rgba(1, 2, 3)",
		"rgba(1, 2, 3, 1.5)",
		"hsl(120, 50, 50%)",
		"hsl(120, 101%, 50%)",
		"hsla(120, 50%, 50%)",
		"not a color",
	}
	for _, raw := range invalid {
		if got, ok := ParseColorString(raw); ok {
			t.Fatalf("ParseColorString(%q) = %+v, want invalid", raw, got)
		}
	}
}

func TestStripHTML(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			name: "inline tags and entities",
			html: `<p>Hello <b>OpenPaste</b> &amp; &lt;friends&gt;!</p>`,
			want: "Hello OpenPaste & <friends>!",
		},
		{
			name: "block tags create line breaks",
			html: `<div>First line</div><p>Second line<br/>Third line</p>`,
			want: "First line\nSecond line\nThird line",
		},
		{
			name: "strips script style head and comments",
			html: `<head><title>Ignored</title></head><style>.a{color:red}</style><script>if (a < b) { alert(1); }</script><!-- secret --><p>Visible</p>`,
			want: "Visible",
		},
		{
			name: "whitespace only html yields empty",
			html: `<div><span>   </span><br></div>`,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripHTML(tt.html); got != tt.want {
				t.Fatalf("StripHTML() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClassifyPriorityAndKinds(t *testing.T) {
	pngBytes := makeTestPNG(t, 12, 8)

	t.Run("color from apple pasteboard color", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{AppleColorFormat},
			AppleColor: &ColorMeta{
				Red:   0.2,
				Green: 0.4,
				Blue:  0.6,
				Alpha: 1.0,
			},
		})
		if !got.Valid || got.Kind != KindColor || got.Metadata.Color == nil {
			t.Fatalf("unexpected clip: %+v", got)
		}
		if got.Metadata.Color.Hex != "#336699" || got.PlainText != "#336699" {
			t.Fatalf("unexpected color clip: %+v", got)
		}
	})

	t.Run("color from text takes priority over html rich text", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/html", "text/plain"},
			Text:    "  #00ff88  ",
			HTML:    `<span>#00ff88</span>`,
		})
		if !got.Valid || got.Kind != KindColor || got.Metadata.Color == nil || got.Metadata.Color.Hex != "#00FF88" {
			t.Fatalf("unexpected color clip: %+v", got)
		}
	})

	t.Run("file takes strict priority over image when Finder provides file url and icon bitmap", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats:     []string{"public.file-url", "public.tiff", "image/png"},
			Files:       []string{"/Users/someone/Docs/../Photos/holiday.png"},
			URIList:     []string{"# comment", "file:///Users/someone/Photos/holiday.png", "file:///Users/someone/My%20File.pdf"},
			ImageBytes:  pngBytes,
			ImageFormat: "image/png",
		})
		if !got.Valid || got.Kind != KindFile || got.Metadata.File == nil {
			t.Fatalf("expected KindFile over KindImage, got %+v", got)
		}
		wantPaths := []string{"/Users/someone/Photos/holiday.png", "/Users/someone/My File.pdf"}
		if len(got.Metadata.File.Paths) != len(wantPaths) {
			t.Fatalf("Paths = %v, want %v", got.Metadata.File.Paths, wantPaths)
		}
		for i := range wantPaths {
			if got.Metadata.File.Paths[i] != wantPaths[i] {
				t.Fatalf("Paths[%d] = %q, want %q", i, got.Metadata.File.Paths[i], wantPaths[i])
			}
		}
		if got.Metadata.File.PrimaryName != "holiday.png" {
			t.Fatalf("PrimaryName = %q, want holiday.png", got.Metadata.File.PrimaryName)
		}
	})

	t.Run("file supports Windows file URIs and backslash paths", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"CF_HDROP"},
			Files:   []string{`C:\Users\someone\docs\..\spec.md`},
			URIList: []string{"file:///C:/Users/someone/report%202026.pdf"},
		})
		if !got.Valid || got.Kind != KindFile || got.Metadata.File == nil {
			t.Fatalf("unexpected Windows file clip: %+v", got)
		}
		if got.Metadata.File.Paths[0] != `C:\Users\someone\spec.md` || got.Metadata.File.Paths[1] != "C:/Users/someone/report 2026.pdf" {
			t.Fatalf("unexpected cleaned Windows paths: %v", got.Metadata.File.Paths)
		}
		if got.Metadata.File.PrimaryName != "spec.md" {
			t.Fatalf("PrimaryName = %q, want spec.md", got.Metadata.File.PrimaryName)
		}
	})

	t.Run("image decodes dimensions from bytes when unspecified", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats:    []string{"image/png"},
			ImageBytes: pngBytes,
		})
		if !got.Valid || got.Kind != KindImage || got.Metadata.Image == nil {
			t.Fatalf("unexpected image clip: %+v", got)
		}
		meta := got.Metadata.Image
		if meta.PixelWidth != 12 || meta.PixelHeight != 8 || meta.ByteSize != len(pngBytes) || meta.FormatLabel != "PNG" {
			t.Fatalf("unexpected ImageMeta: %+v", meta)
		}
	})

	t.Run("image from format marker without bytes", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats:     []string{"public.tiff"},
			ImageWidth:  640,
			ImageHeight: 480,
		})
		if !got.Valid || got.Kind != KindImage || got.Metadata.Image == nil {
			t.Fatalf("unexpected image clip: %+v", got)
		}
		if got.Metadata.Image.FormatLabel != "TIFF" || got.Metadata.Image.PixelWidth != 640 || got.Metadata.Image.PixelHeight != 480 {
			t.Fatalf("unexpected ImageMeta: %+v", got.Metadata.Image)
		}
	})

	t.Run("link from single line text takes priority over html", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/html", "text/plain"},
			Text:    "  https://Example.COM:8443/docs?q=1  ",
			HTML:    `<a href="https://Example.COM:8443/docs?q=1">Docs</a>`,
		})
		if !got.Valid || got.Kind != KindLink || got.Metadata.Link == nil {
			t.Fatalf("unexpected link clip: %+v", got)
		}
		if got.Metadata.Link.URL != "https://Example.COM:8443/docs?q=1" || got.Metadata.Link.Host != "example.com:8443" {
			t.Fatalf("unexpected LinkMeta: %+v", got.Metadata.Link)
		}
	})

	t.Run("link from non-file URIList", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/uri-list"},
			URIList: []string{"# bookmarks", "https://github.com/DeepenLau/OpenPaste"},
		})
		if !got.Valid || got.Kind != KindLink || got.Metadata.Link == nil || got.Metadata.Link.Host != "github.com" {
			t.Fatalf("unexpected link clip: %+v", got)
		}
	})

	t.Run("non-http URL or multiline URL falls back to text", func(t *testing.T) {
		for _, text := range []string{
			"ftp://files.example.com/archive.zip",
			"https://example.com\nhttps://example.org",
			"https://example.com with trailing words",
			"http://",
			"mailto:test@example.com",
		} {
			got := Classify(ClipboardProbe{Text: text})
			if !got.Valid || got.Kind != KindText {
				t.Fatalf("Classify(%q) = kind %q valid %v, want KindText", text, got.Kind, got.Valid)
			}
		}
	})

	t.Run("rich text uses plain text when provided", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/html", "text/plain"},
			Text:    "Hello\nWorld",
			HTML:    "<p>Hello</p><p>World</p>",
		})
		if !got.Valid || got.Kind != KindRichText || got.Metadata.RichText == nil {
			t.Fatalf("unexpected rich text clip: %+v", got)
		}
		if got.PlainText != "Hello\nWorld" || got.Metadata.RichText.FormatLabel != "HTML" || got.Metadata.RichText.LineCount != 2 {
			t.Fatalf("unexpected RichTextMeta: %+v", got)
		}
	})

	t.Run("rich text extracts plain text from HTML when Text is empty", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/html"},
			HTML:    `<style>p{color:red}</style><p>剪贴板 <b>HTML</b></p>`,
		})
		if !got.Valid || got.Kind != KindRichText || got.PlainText != "剪贴板 HTML" {
			t.Fatalf("unexpected HTML-only rich text clip: %+v", got)
		}
	})

	t.Run("rich text extracts plain text from RTF when Text is empty", func(t *testing.T) {
		rtf := []byte(`{\rtf1\ansi{\fonttbl\f0 Helvetica;}\f0\fs24 Hello \b World\b0\par Line 2}`)
		got := Classify(ClipboardProbe{
			Formats: []string{"public.rtf"},
			RTF:     rtf,
		})
		if !got.Valid || got.Kind != KindRichText || got.Metadata.RichText == nil {
			t.Fatalf("unexpected RTF clip: %+v", got)
		}
		if got.PlainText != "Hello World\nLine 2" || got.Metadata.RichText.FormatLabel != "RTF" {
			t.Fatalf("unexpected RTF extracted text: %q, meta=%+v", got.PlainText, got.Metadata.RichText)
		}
	})

	t.Run("plain text populates char and line counts", func(t *testing.T) {
		got := Classify(ClipboardProbe{
			Formats: []string{"text/plain"},
			Text:    "第一行\r\n第二行",
		})
		if !got.Valid || got.Kind != KindText || got.Metadata.Text == nil {
			t.Fatalf("unexpected text clip: %+v", got)
		}
		if got.Metadata.Text.CharCount != 8 || got.Metadata.Text.LineCount != 2 {
			t.Fatalf("unexpected TextMeta: %+v", got.Metadata.Text)
		}
	})

	t.Run("whitespace-only and unparseable binary return invalid", func(t *testing.T) {
		invalids := []ClipboardProbe{
			{},
			{Text: "   \t\r\n  "},
			{Formats: []string{"application/octet-stream"}},
			{Formats: []string{"text/html"}, HTML: "<div>   </div>"},
			{Formats: []string{"public.rtf"}, RTF: []byte(`{\rtf1\ansi{\fonttbl\f0 Helvetica;}}`)},
			{Formats: []string{AppleColorFormat}},
		}
		for i, probe := range invalids {
			got := Classify(probe)
			if got.Valid {
				t.Fatalf("case %d: expected Valid=false, got %+v", i, got)
			}
		}
	})
}

func TestClassifyContentHashDeterministicAndKindScoped(t *testing.T) {
	a1 := Classify(ClipboardProbe{Text: "hello world"})
	a2 := Classify(ClipboardProbe{Text: "hello world"})
	if a1.ContentHash != a2.ContentHash {
		t.Fatalf("identical text produced different hashes: %s vs %s", a1.ContentHash, a2.ContentHash)
	}
	if _, err := ParseBlobHash(string(a1.ContentHash)); err != nil {
		t.Fatalf("ContentHash is not a valid BlobHash: %v", err)
	}

	c1 := Classify(ClipboardProbe{Text: "#ff0000"})
	c2 := Classify(ClipboardProbe{Text: "rgb(255, 0, 0)"})
	if c1.ContentHash != c2.ContentHash {
		t.Fatalf("equivalent normalized colors should share ContentHash: %s vs %s", c1.ContentHash, c2.ContentHash)
	}

	rich := Classify(ClipboardProbe{Text: "hello world", HTML: "<p>hello world</p>"})
	if rich.ContentHash == a1.ContentHash {
		t.Fatalf("RichText and Text must not collide on ContentHash")
	}

	file := Classify(ClipboardProbe{Files: []string{"https://example.com"}})
	link := Classify(ClipboardProbe{Text: "https://example.com"})
	if file.ContentHash == link.ContentHash {
		t.Fatalf("File and Link must not collide on ContentHash")
	}
}
