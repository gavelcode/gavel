package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
)

func TestPasswordChangeGatePermitsOnlyTheThreeOperationsOnTheOwnAccount(t *testing.T) {
	gate := authapi.PasswordChangeGate{}

	assert.True(t, gate.Permits(authapi.ReadOwnProfile))
	assert.True(t, gate.Permits(authapi.ChangeOwnPassword))
	assert.True(t, gate.Permits(authapi.EndOwnSession))
	assert.False(t, gate.Permits("create-token"))
	assert.False(t, gate.Permits(""))
}
