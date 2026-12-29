package httpx

import (
	"encoding/base64"
	"strconv"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

var errUnreadableCursor = failure.New("the cursor is not one this list gave: send the next_cursor of the previous page exactly as it came", failure.Validation)

func PageLimit(limit *int, fallback int) int {
	if limit == nil || *limit <= 0 {
		return fallback
	}
	if *limit > MaxPageLimit {
		return MaxPageLimit
	}
	return *limit
}

func PageFromCursor(limit *int, cursor *string) (int, int, error) {
	lim := PageLimit(limit, DefaultPageLimit)
	if cursor == nil || *cursor == "" {
		return lim, 0, nil
	}
	offset := decodeOffset(*cursor)
	if offset < 0 {
		return 0, 0, errUnreadableCursor
	}
	return lim, offset, nil
}

func NextCursor(consumed, total int) *string {
	if consumed >= total {
		return nil
	}
	c := encodeOffset(consumed)
	return &c
}

func encodeOffset(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeOffset(cursor string) int {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(string(raw))
	if err != nil || n < 0 || encodeOffset(n) != cursor {
		return -1
	}
	return n
}
