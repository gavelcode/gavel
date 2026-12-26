package apitoken

import "time"

type Validity struct {
	expiresAt time.Time
	revoked   bool
}

func NewValidity(expiresAt time.Time, revoked bool) Validity {
	return Validity{expiresAt: expiresAt, revoked: revoked}
}

func (v Validity) HasEnded(reference time.Time) bool {
	if v.revoked {
		return true
	}
	if v.expiresAt.IsZero() {
		return false
	}
	return !reference.Before(v.expiresAt)
}
