package apitoken_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

func TestValidityPastEndIgnoresRevocation(t *testing.T) {
	expiresAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

	assert.False(t, apitoken.NewValidity(time.Time{}, true).PastEnd(expiresAt))
	assert.False(t, apitoken.NewValidity(expiresAt, true).PastEnd(expiresAt.Add(-time.Hour)))
	assert.True(t, apitoken.NewValidity(expiresAt, true).PastEnd(expiresAt))
	assert.False(t, apitoken.NewValidity(expiresAt, false).PastEnd(expiresAt.Add(-time.Nanosecond)))
}

func TestValidityHasEnded(t *testing.T) {
	expiresAt := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		expiresAt time.Time
		revoked   bool
		at        time.Time
		want      bool
	}{
		{name: "never expires", expiresAt: time.Time{}, at: expiresAt.AddDate(100, 0, 0), want: false},
		{name: "before the expiry", expiresAt: expiresAt, at: expiresAt.Add(-time.Nanosecond), want: false},
		{name: "exactly at the expiry", expiresAt: expiresAt, at: expiresAt, want: true},
		{name: "after the expiry", expiresAt: expiresAt, at: expiresAt.Add(time.Second), want: true},
		{name: "revoked without expiry", expiresAt: time.Time{}, revoked: true, at: expiresAt, want: true},
		{name: "revoked before the expiry", expiresAt: expiresAt, revoked: true, at: expiresAt.Add(-time.Hour), want: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, apitoken.NewValidity(tcase.expiresAt, tcase.revoked).HasEnded(tcase.at))
		})
	}
}
