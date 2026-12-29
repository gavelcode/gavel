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
	return v.revoked || v.PastEnd(reference)
}

func (v Validity) PastEnd(reference time.Time) bool {
	if v.expiresAt.IsZero() {
		return false
	}
	return !reference.Before(v.expiresAt)
}
