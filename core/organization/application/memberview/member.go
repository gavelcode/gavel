package memberview

import "time"

type Member struct {
	UserID             string
	TenantID           string
	Email              string
	DisplayName        string
	Role               string
	Admitted           bool
	PersonActive       bool
	OrganizationActive bool
	OrganizationName   string
	Pending            bool
	ActiveSince        time.Time
}
