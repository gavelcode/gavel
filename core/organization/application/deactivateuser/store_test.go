package deactivateuser_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/repositories"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

var errStoreDown = errors.New("the store is down")

type downUsers struct {
	repositories.UserRepository
}

func (downUsers) ChangeMember(context.Context, tenant.TenantID, uservo.UserID, func(*user.User, uservo.OtherAdministrators) error) error {
	return errStoreDown
}

func TestExecuteSaysWhatItWasDoingWhenTheStoreIsDown(t *testing.T) {
	tenantID := uuid.NewString()
	memberID := uuid.NewString()
	cmd, err := deactivateuser.NewCommand(tenantID, memberID, time.Now())
	require.NoError(t, err)

	_, err = deactivateuser.NewHandler(downUsers{}).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, errStoreDown)
	assert.Contains(t, err.Error(), "deactivate the user")
}

func TestNewHandlerPanicsOnNilUsers(t *testing.T) {
	assert.Panics(t, func() { deactivateuser.NewHandler(nil) })
}
