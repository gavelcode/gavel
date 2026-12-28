package tokenstanding

import "github.com/usegavel/gavel/core/authentication/application/listmytokens"

type Missing struct {
	PersonNotActive       bool
	OrganizationNotActive bool
	PasswordToChange      bool
}

type Result struct {
	Missing Missing
	Working []listmytokens.TokenSummary
	OnHold  []listmytokens.TokenSummary
	Refused []listmytokens.TokenSummary
}
