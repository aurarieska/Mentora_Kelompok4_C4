package helper

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPageLimit = 10
	MaxPageLimit     = 100
)

var ErrInvalidCursor = errors.New("invalid cursor")

// EncodeCursor menyandikan pasangan (created_at_unix_nano, id) menjadi base64
// sesuai kontrak Push 6: base64(created_at_unix_nano + "|" + id).
func EncodeCursor(createdAt time.Time, id int) string {
	raw := fmt.Sprintf("%d|%d", createdAt.UTC().UnixNano(), id)
	return base64.URLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor menguraikan cursor base64 kembali menjadi (createdAt, id).
func DecodeCursor(encoded string) (time.Time, int, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return time.Time{}, 0, ErrInvalidCursor
	}

	rawBytes, err := base64.URLEncoding.DecodeString(trimmed)
	if err != nil {
		rawBytes, err = base64.StdEncoding.DecodeString(trimmed)
		if err != nil {
			return time.Time{}, 0, ErrInvalidCursor
		}
	}

	parts := strings.Split(string(rawBytes), "|")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return time.Time{}, 0, ErrInvalidCursor
	}

	unixNano, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, 0, ErrInvalidCursor
	}

	id, err := strconv.Atoi(parts[1])
	if err != nil || id <= 0 {
		return time.Time{}, 0, ErrInvalidCursor
	}

	return time.Unix(0, unixNano).UTC(), id, nil
}

// ParseLimit memvalidasi query limit: kosong -> DefaultPageLimit (10),
// > MaxPageLimit (100) -> di-clamp ke MaxPageLimit (100), <= 0 / non-angka -> error.
func ParseLimit(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultPageLimit, nil
	}

	limit, err := strconv.Atoi(trimmed)
	if err != nil || limit <= 0 {
		return 0, errors.New("limit harus bilangan bulat positif")
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	return limit, nil
}
