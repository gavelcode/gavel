package httpx_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestPageFromCursorDefaults(t *testing.T) {
	limit, offset, err := httpx.PageFromCursor(nil, nil)

	require.NoError(t, err)
	assert.Equal(t, 50, limit)
	assert.Equal(t, 0, offset)
}

func TestPageFromCursorCustomLimit(t *testing.T) {
	lim := 20
	limit, offset, err := httpx.PageFromCursor(&lim, nil)

	require.NoError(t, err)
	assert.Equal(t, 20, limit)
	assert.Equal(t, 0, offset)
}

func TestPageFromCursorZeroLimitFallsToDefault(t *testing.T) {
	lim := 0
	limit, _, err := httpx.PageFromCursor(&lim, nil)

	require.NoError(t, err)
	assert.Equal(t, 50, limit)
}

func TestPageFromCursorNegativeLimitFallsToDefault(t *testing.T) {
	lim := -5
	limit, _, err := httpx.PageFromCursor(&lim, nil)

	require.NoError(t, err)
	assert.Equal(t, 50, limit)
}

func TestPageFromCursorValidCursor(t *testing.T) {
	lim := 10
	cursor := httpx.NextCursor(0, 100)
	require.NotNil(t, cursor)

	limit, offset, err := httpx.PageFromCursor(&lim, cursor)

	require.NoError(t, err)
	assert.Equal(t, 10, limit)
	assert.Equal(t, 0, offset)
}

func TestPageFromCursorEmptyCursor(t *testing.T) {
	empty := ""
	_, offset, err := httpx.PageFromCursor(nil, &empty)

	require.NoError(t, err)
	assert.Equal(t, 0, offset)
}

func TestPageFromCursorRefusesACursorThatIsNotANextCursor(t *testing.T) {
	good := httpx.NextCursor(25, 100)
	require.NotNil(t, good)
	tests := map[string]string{
		"notBase64":      "not-valid-base64!!!",
		"decodesToText":  "zzz",
		"repadded":       *good + "==",
		"negativeOffset": "LTU",
		"leadingZero":    "MDI1",
		"nonCanonical":   "MjZ",
	}
	for name, cursor := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, err := httpx.PageFromCursor(nil, &cursor)

			require.Error(t, err)
			assert.Equal(t, apperr.Validation, apperr.Of(err))
			assert.Contains(t, err.Error(), "next_cursor")
		})
	}
}

func TestNextCursorReturnsNilWhenExhausted(t *testing.T) {
	cursor := httpx.NextCursor(50, 50)

	assert.Nil(t, cursor)
}

func TestNextCursorReturnsNilWhenBeyondTotal(t *testing.T) {
	cursor := httpx.NextCursor(60, 50)

	assert.Nil(t, cursor)
}

func TestNextCursorReturnsValueWhenMore(t *testing.T) {
	cursor := httpx.NextCursor(20, 50)

	require.NotNil(t, cursor)
	assert.NotEmpty(t, *cursor)
}

func TestCursorRoundTrip(t *testing.T) {
	cursor := httpx.NextCursor(25, 100)
	require.NotNil(t, cursor)

	_, offset, err := httpx.PageFromCursor(nil, cursor)

	require.NoError(t, err)
	assert.Equal(t, 25, offset)
}

func TestPageFromCursorCapsTheLimitAtWhatTheContractSays(t *testing.T) {
	lim := 5000
	limit, _, err := httpx.PageFromCursor(&lim, nil)

	require.NoError(t, err)
	assert.Equal(t, 200, limit)
}

func TestPageFromCursorKeepsTheMaximumItself(t *testing.T) {
	lim := 200
	limit, _, err := httpx.PageFromCursor(&lim, nil)

	require.NoError(t, err)
	assert.Equal(t, 200, limit)
}

func TestPageLimitUsesTheFallbackWhenNoneIsAsked(t *testing.T) {
	assert.Equal(t, 10, httpx.PageLimit(nil, 10))
}

func TestPageLimitUsesTheFallbackForANonPositiveLimit(t *testing.T) {
	lim := 0
	assert.Equal(t, 10, httpx.PageLimit(&lim, 10))
}

func TestPageLimitCapsABiggerLimit(t *testing.T) {
	lim := 201
	assert.Equal(t, 200, httpx.PageLimit(&lim, 10))
}

func TestPageLimitKeepsASmallerLimit(t *testing.T) {
	lim := 7
	assert.Equal(t, 7, httpx.PageLimit(&lim, 10))
}
