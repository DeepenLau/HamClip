package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

var (
	ErrInvalidClipItemID = errors.New("invalid clip item id")
	ErrInvalidPinboardID = errors.New("invalid pinboard id")
	ErrInvalidBlobHash   = errors.New("invalid blob hash")
	ErrInvalidAppID      = errors.New("invalid app id")
	ErrInvalidColorHex   = errors.New("invalid color hex")
)

type ClipItemID string

func NewClipItemID() (ClipItemID, error) {
	id, err := newUUIDv4()
	if err != nil {
		return "", err
	}
	return ClipItemID(id), nil
}

func ParseClipItemID(raw string) (ClipItemID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidClipItemID
	}
	return ClipItemID(trimmed), nil
}

func (id ClipItemID) String() string {
	return string(id)
}

type PinboardID string

func NewPinboardID() (PinboardID, error) {
	id, err := newUUIDv4()
	if err != nil {
		return "", err
	}
	return PinboardID(id), nil
}

func ParsePinboardID(raw string) (PinboardID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidPinboardID
	}
	return PinboardID(trimmed), nil
}

func (id PinboardID) String() string {
	return string(id)
}

type BlobHash string

func ParseBlobHash(raw string) (BlobHash, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 64 {
		return "", ErrInvalidBlobHash
	}
	var out [64]byte
	for i := 0; i < 64; i++ {
		c := trimmed[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
			out[i] = c
		case c >= 'A' && c <= 'F':
			out[i] = c + ('a' - 'A')
		default:
			return "", ErrInvalidBlobHash
		}
	}
	return BlobHash(out[:]), nil
}

func HashBytes(data []byte) BlobHash {
	sum := sha256.Sum256(data)
	return BlobHash(hex.EncodeToString(sum[:]))
}

func (h BlobHash) Prefix() string {
	if len(h) < 2 {
		return string(h)
	}
	return string(h[:2])
}

func (h BlobHash) String() string {
	return string(h)
}

type AppID string

func ParseAppID(raw string) (AppID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidAppID
	}
	return AppID(trimmed), nil
}

func (id AppID) String() string {
	return string(id)
}

type ColorHex string

func ParseColorHex(raw string) (ColorHex, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 7 && len(trimmed) != 9 {
		return "", ErrInvalidColorHex
	}
	if trimmed[0] != '#' {
		return "", ErrInvalidColorHex
	}
	var buf [9]byte
	buf[0] = '#'
	for i := 1; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case c >= '0' && c <= '9', c >= 'A' && c <= 'F':
			buf[i] = c
		case c >= 'a' && c <= 'f':
			buf[i] = c - ('a' - 'A')
		default:
			return "", ErrInvalidColorHex
		}
	}
	return ColorHex(buf[:len(trimmed)]), nil
}

func (c ColorHex) String() string {
	return string(c)
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])
	return string(out[:]), nil
}
