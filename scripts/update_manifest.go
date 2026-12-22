//go:build ignore

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Manifest matches github.com/egoist/mygo@v0.11.1/internal/update.Manifest.
type Manifest struct {
	Version   string `json:"version"`
	Notes     string `json:"notes,omitempty"`
	Date      string `json:"date,omitempty"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
}

func main() {
	var (
		version       string
		notes         string
		notesFile     string
		dateStr       string
		downloadURL   string
		filePath      string
		outPath       string
		keyFile       string
		unsigned      bool
		verifyMode    bool
		manifestPath  string
		publicKey     string
		publicKeyFile string
		keygenOut     string
	)

	flag.StringVar(&version, "version", "", "semantic version (e.g. 0.1.0)")
	flag.StringVar(&notes, "notes", "", "release notes in Markdown")
	flag.StringVar(&notesFile, "notes-file", "", "path to file containing release notes")
	flag.StringVar(&dateStr, "date", "", "RFC 3339 build timestamp (defaults to UTC now)")
	flag.StringVar(&downloadURL, "url", "", "download URL for the release artifact")
	flag.StringVar(&filePath, "file", "", "path to release artifact to hash and sign/verify")
	flag.StringVar(&outPath, "out", "", "output manifest JSON path")
	flag.StringVar(&keyFile, "key-file", "", "path to base64 Ed25519 private key file (falls back to OPENPASTE_UPDATE_SIGNING_KEY)")
	flag.BoolVar(&unsigned, "unsigned", false, "emit manifest with empty signature for local dry-run")
	flag.BoolVar(&verifyMode, "verify", false, "verify --manifest against --file and --public-key")
	flag.StringVar(&manifestPath, "manifest", "", "manifest JSON path to verify")
	flag.StringVar(&publicKey, "public-key", "", "base64 Ed25519 public key for --verify")
	flag.StringVar(&publicKeyFile, "public-key-file", "", "path to base64 Ed25519 public key file for --verify")
	flag.StringVar(&keygenOut, "keygen-out", "", "generate a new Ed25519 keypair into this directory and exit")
	flag.Parse()

	switch {
	case strings.TrimSpace(keygenOut) != "":
		if err := runKeygen(keygenOut); err != nil {
			fatalf("%v", err)
		}
	case verifyMode:
		if err := runVerify(manifestPath, filePath, publicKey, publicKeyFile); err != nil {
			fatalf("%v", err)
		}
	default:
		if err := runEmit(emitOptions{
			version:     version,
			notes:       notes,
			notesFile:   notesFile,
			dateStr:     dateStr,
			downloadURL: downloadURL,
			filePath:    filePath,
			outPath:     outPath,
			keyFile:     keyFile,
			unsigned:    unsigned,
		}); err != nil {
			fatalf("%v", err)
		}
	}
}

type emitOptions struct {
	version     string
	notes       string
	notesFile   string
	dateStr     string
	downloadURL string
	filePath    string
	outPath     string
	keyFile     string
	unsigned    bool
}

func runKeygen(outDir string) error {
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return fmt.Errorf("create keygen dir: %w", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate ed25519 keypair: %w", err)
	}

	privPath := filepath.Join(outDir, "update-private.key")
	pubPath := filepath.Join(outDir, "update-public.key")
	privB64 := base64.StdEncoding.EncodeToString(priv) + "\n"
	pubB64 := base64.StdEncoding.EncodeToString(pub) + "\n"

	if err := os.WriteFile(privPath, []byte(privB64), 0o600); err != nil {
		return fmt.Errorf("write private key: %w", err)
	}
	if err := os.WriteFile(pubPath, []byte(pubB64), 0o644); err != nil {
		return fmt.Errorf("write public key: %w", err)
	}

	fmt.Printf("generated private_key=%s public_key=%s public_key_b64=%s\n",
		privPath, pubPath, strings.TrimSpace(pubB64))
	return nil
}

func runEmit(opts emitOptions) error {
	version := strings.TrimSpace(opts.version)
	downloadURL := strings.TrimSpace(opts.downloadURL)
	filePath := strings.TrimSpace(opts.filePath)
	outPath := strings.TrimSpace(opts.outPath)

	if version == "" {
		return errors.New("--version is required")
	}
	if downloadURL == "" {
		return errors.New("--url is required")
	}
	if filePath == "" {
		return errors.New("--file is required")
	}
	if outPath == "" {
		return errors.New("--out is required")
	}

	notes := opts.notes
	if strings.TrimSpace(opts.notesFile) != "" {
		rawNotes, err := os.ReadFile(opts.notesFile)
		if err != nil {
			return fmt.Errorf("read --notes-file: %w", err)
		}
		notes = strings.TrimSpace(string(rawNotes))
	}

	dateStr := strings.TrimSpace(opts.dateStr)
	if dateStr == "" {
		dateStr = time.Now().UTC().Format(time.RFC3339)
	} else if _, err := time.Parse(time.RFC3339, dateStr); err != nil {
		return fmt.Errorf("invalid --date (must be RFC 3339): %w", err)
	}

	digest, size, err := hashFileSHA256(filePath)
	if err != nil {
		return err
	}

	var signature string
	if !opts.unsigned {
		priv, err := loadPrivateKey(opts.keyFile)
		if err != nil {
			return err
		}
		signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest[:]))
	}

	manifest := Manifest{
		Version:   version,
		Notes:     notes,
		Date:      dateStr,
		URL:       downloadURL,
		Size:      size,
		Signature: signature,
	}

	payload, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	payload = append(payload, '\n')

	if err := writeFileAtomic(outPath, payload); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}

	signedState := "signed"
	if opts.unsigned {
		signedState = "unsigned"
	}
	fmt.Printf("wrote manifest=%s version=%s size=%d sha256=%s mode=%s\n",
		outPath, version, size, hex.EncodeToString(digest[:]), signedState)
	return nil
}

func runVerify(manifestPath, filePath, publicKey, publicKeyFile string) error {
	if strings.TrimSpace(manifestPath) == "" {
		return errors.New("--manifest is required with --verify")
	}
	if strings.TrimSpace(filePath) == "" {
		return errors.New("--file is required with --verify")
	}

	pub, err := loadPublicKey(publicKey, publicKeyFile)
	if err != nil {
		return err
	}

	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		return fmt.Errorf("parse manifest JSON: %w", err)
	}
	if strings.TrimSpace(m.Signature) == "" {
		return errors.New("manifest signature is empty")
	}

	digest, size, err := hashFileSHA256(filePath)
	if err != nil {
		return err
	}
	if size != m.Size {
		return fmt.Errorf("file size mismatch: file=%d manifest=%d", size, m.Size)
	}

	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(m.Signature))
	if err != nil {
		return fmt.Errorf("decode signature base64: %w", err)
	}
	if !ed25519.Verify(pub, digest[:], sigBytes) {
		return errors.New("ed25519 signature verification failed")
	}

	fmt.Printf("verified ok manifest=%s version=%s size=%d sha256=%s\n",
		manifestPath, m.Version, size, hex.EncodeToString(digest[:]))
	return nil
}

func loadPrivateKey(keyFile string) (ed25519.PrivateKey, error) {
	var raw string
	if strings.TrimSpace(keyFile) != "" {
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read --key-file: %w", err)
		}
		raw = string(b)
	} else {
		raw = os.Getenv("OPENPASTE_UPDATE_SIGNING_KEY")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("missing signing key: pass --key-file, set OPENPASTE_UPDATE_SIGNING_KEY, or pass --unsigned for dry-run")
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid ed25519 private key (expected base64-encoded 64-byte key)")
	}
	return ed25519.PrivateKey(b), nil
}

func loadPublicKey(rawFlag, keyFile string) (ed25519.PublicKey, error) {
	raw := strings.TrimSpace(rawFlag)
	if raw == "" && strings.TrimSpace(keyFile) != "" {
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read --public-key-file: %w", err)
		}
		raw = strings.TrimSpace(string(b))
	}
	if raw == "" {
		return nil, errors.New("missing public key: pass --public-key or --public-key-file")
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key (expected base64-encoded 32-byte key)")
	}
	return ed25519.PublicKey(b), nil
}

func hashFileSHA256(path string) ([32]byte, int64, error) {
	var zero [32]byte
	f, err := os.Open(path)
	if err != nil {
		return zero, 0, fmt.Errorf("open artifact %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return zero, 0, fmt.Errorf("hash artifact %s: %w", path, err)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, n, nil
}

func writeFileAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "update_manifest: "+format+"\n", args...)
	os.Exit(1)
}
