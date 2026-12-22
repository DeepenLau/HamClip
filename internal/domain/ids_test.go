package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"testing"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewClipItemID(t *testing.T) {
	id1, err := NewClipItemID()
	if err != nil {
		t.Fatalf("NewClipItemID() error = %v", err)
	}
	id2, err := NewClipItemID()
	if err != nil {
		t.Fatalf("NewClipItemID() second error = %v", err)
	}
	if !uuidV4Pattern.MatchString(id1.String()) {
		t.Fatalf("id1 = %q does not match UUID v4 pattern", id1)
	}
	if !uuidV4Pattern.MatchString(id2.String()) {
		t.Fatalf("id2 = %q does not match UUID v4 pattern", id2)
	}
	if id1 == id2 {
		t.Fatalf("expected distinct clip item IDs, got identical %q", id1)
	}
}

func TestParseClipItemID(t *testing.T) {
	got, err := ParseClipItemID("  clip-123  ")
	if err != nil {
		t.Fatalf("ParseClipItemID valid error = %v", err)
	}
	if got != ClipItemID("clip-123") || got.String() != "clip-123" {
		t.Fatalf("ParseClipItemID = %q, want %q", got, "clip-123")
	}

	for _, raw := range []string{"", "   ", "\t\n"} {
		if _, err := ParseClipItemID(raw); !errors.Is(err, ErrInvalidClipItemID) {
			t.Fatalf("ParseClipItemID(%q) error = %v, want ErrInvalidClipItemID", raw, err)
		}
	}
}

func TestNewPinboardID(t *testing.T) {
	id1, err := NewPinboardID()
	if err != nil {
		t.Fatalf("NewPinboardID() error = %v", err)
	}
	id2, err := NewPinboardID()
	if err != nil {
		t.Fatalf("NewPinboardID() second error = %v", err)
	}
	if !uuidV4Pattern.MatchString(id1.String()) {
		t.Fatalf("id1 = %q does not match UUID v4 pattern", id1)
	}
	if id1 == id2 {
		t.Fatalf("expected distinct pinboard IDs, got identical %q", id1)
	}
}

func TestParsePinboardID(t *testing.T) {
	got, err := ParsePinboardID("\tpin-42\n")
	if err != nil {
		t.Fatalf("ParsePinboardID valid error = %v", err)
	}
	if got != PinboardID("pin-42") || got.String() != "pin-42" {
		t.Fatalf("ParsePinboardID = %q, want %q", got, "pin-42")
	}

	for _, raw := range []string{"", " ", "\r\n"} {
		if _, err := ParsePinboardID(raw); !errors.Is(err, ErrInvalidPinboardID) {
			t.Fatalf("ParsePinboardID(%q) error = %v, want ErrInvalidPinboardID", raw, err)
		}
	}
}

func TestBlobHash(t *testing.T) {
	sum := sha256.Sum256([]byte("openpaste"))
	wantHex := hex.EncodeToString(sum[:])

	hashed := HashBytes([]byte("openpaste"))
	if hashed.String() != wantHex {
		t.Fatalf("HashBytes = %q, want %q", hashed, wantHex)
	}
	if hashed.Prefix() != wantHex[:2] {
		t.Fatalf("Prefix() = %q, want %q", hashed.Prefix(), wantHex[:2])
	}

	parsed, err := ParseBlobHash("  " + strings.ToUpper(wantHex) + "  ")
	if err != nil {
		t.Fatalf("ParseBlobHash uppercase error = %v", err)
	}
	if parsed != hashed {
		t.Fatalf("ParseBlobHash = %q, want %q", parsed, hashed)
	}

	invalid := []string{
		"",
		wantHex[:63],
		wantHex + "a",
		strings.Repeat("g", 64),
		strings.Repeat("0", 63) + "!",
	}
	for _, raw := range invalid {
		if _, err := ParseBlobHash(raw); !errors.Is(err, ErrInvalidBlobHash) {
			t.Fatalf("ParseBlobHash(%q) error = %v, want ErrInvalidBlobHash", raw, err)
		}
	}

	if got := BlobHash("a").Prefix(); got != "a" {
		t.Fatalf("short BlobHash.Prefix() = %q, want %q", got, "a")
	}
}

func TestParseAppID(t *testing.T) {
	got, err := ParseAppID("  com.apple.Safari  ")
	if err != nil {
		t.Fatalf("ParseAppID valid error = %v", err)
	}
	if got != AppID("com.apple.Safari") || got.String() != "com.apple.Safari" {
		t.Fatalf("ParseAppID = %q, want %q", got, "com.apple.Safari")
	}

	for _, raw := range []string{"", "   ", "\n"} {
		if _, err := ParseAppID(raw); !errors.Is(err, ErrInvalidAppID) {
			t.Fatalf("ParseAppID(%q) error = %v, want ErrInvalidAppID", raw, err)
		}
	}
}

func TestParseColorHex(t *testing.T) {
	valid := []struct {
		raw  string
		want ColorHex
	}{
		{raw: "#1f6feb", want: "#1F6FEB"},
		{raw: "  #00aa88ff  ", want: "#00AA88FF"},
		{raw: "#ABCDEF", want: "#ABCDEF"},
		{raw: "#12345678", want: "#12345678"},
	}
	for _, tt := range valid {
		got, err := ParseColorHex(tt.raw)
		if err != nil {
			t.Fatalf("ParseColorHex(%q) error = %v", tt.raw, err)
		}
		if got != tt.want || got.String() != string(tt.want) {
			t.Fatalf("ParseColorHex(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}

	invalid := []string{
		"",
		"1F6FEB",
		"#FFF",
		"#FFFF",
		"#12345",
		"#1234567",
		"#123456789",
		"#GGGGGG",
		"#12345Z",
	}
	for _, raw := range invalid {
		if _, err := ParseColorHex(raw); !errors.Is(err, ErrInvalidColorHex) {
			t.Fatalf("ParseColorHex(%q) error = %v, want ErrInvalidColorHex", raw, err)
		}
	}
}
