package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
)

func TestPasswordChangeGatePermitsOnlyTheThreeRoutesOfTheOwnAccount(t *testing.T) {
	gate := authapi.PasswordChangeGate{}

	assert.True(t, gate.Permits("GET", "/me"))
	assert.True(t, gate.Permits("POST", "/me/password"))
	assert.True(t, gate.Permits("DELETE", "/sessions/current"))
	assert.False(t, gate.Permits("POST", "/me/tokens"))
	assert.False(t, gate.Permits("GET", "/me/tokens"))
	assert.False(t, gate.Permits("DELETE", "/me"))
	assert.False(t, gate.Permits("GET", "/projects"))
	assert.False(t, gate.Permits("GET", ""))
}
