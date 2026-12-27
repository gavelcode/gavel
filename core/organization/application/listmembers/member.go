package listmembers

import "time"

type Member struct {
	UserID      string
	Email       string
	DisplayName string
	Role        string
	IsActive    bool
	Pending     bool
	CreatedAt   time.Time
}
