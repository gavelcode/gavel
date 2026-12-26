package projectids_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getid"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/infrastructure/projectids"
)

var testTenant = tenant.NewTenantID(uuid.New())

type fakeFinder struct {
	id  string
	err error
	key string
}

func (f *fakeFinder) IDOf(_ context.Context, _ tenant.TenantID, key string) (string, error) {
	f.key = key
	return f.id, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { projectids.New(nil) })
}

func TestIDOfAsksTheProjectContextForTheIdOfTheKey(t *testing.T) {
	finder := &fakeFinder{id: "11111111-1111-1111-1111-111111111111"}

	id, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, "core")

	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", id)
	assert.Equal(t, "core", finder.key)
}

func TestIDOfOfAnUnknownProjectKeepsTheNotFoundKind(t *testing.T) {
	finder := &fakeFinder{err: fmt.Errorf("%w: core", aggregates.ErrProjectNotFound)}

	_, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, "core")

	require.ErrorIs(t, err, aggregates.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestIDOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")

	_, err := projectids.New(getid.NewHandler(&fakeFinder{err: boom})).IDOf(context.Background(), testTenant, "core")

	require.ErrorIs(t, err, boom)
}

func TestIDOfRejectsAnEmptyKey(t *testing.T) {
	_, err := projectids.New(getid.NewHandler(&fakeFinder{})).IDOf(context.Background(), testTenant, " ")

	require.ErrorIs(t, err, getid.ErrInvalidQuery)
}
