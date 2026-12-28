package tokenstanding

import "github.com/usegavel/gavel/core/authentication/application/listmytokens"

type Result struct {
	Working []listmytokens.TokenSummary
	OnHold  []listmytokens.TokenSummary
	Refused []listmytokens.TokenSummary
}
