package listmembers

import "time"

type Member struct {
	UserID      string
	Email       string
	DisplayName string
	Role        string
	IsActive    bool
	CreatedAt   time.Time
}
