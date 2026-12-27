package resolveprincipal

import "time"

type Principal struct {
	UserID             string
	TenantID           string
	Email              string
	DisplayName        string
	Role               string
	MustChangePassword bool
	ViaAPIToken        bool
	APITokenID         string
	APITokenEndsAt     time.Time
	Permissions        []string
	WhyNot             map[string]string
}
