package memberbyemail

import "time"

type Result struct {
	UserID      string
	TenantID    string
	Email       string
	DisplayName string
	Role        string
	Admitted    bool
	Pending     bool
	ActiveSince time.Time
}
