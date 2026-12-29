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
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	"github.com/usegavel/gavel/core/project/application/getid"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenantText = "22222222-2222-2222-2222-222222222222"

var testTenant = tenant.NewTenantID(uuid.MustParse(testTenantText))

func keyOf(t *testing.T, raw string) projectvo.Key {
	t.Helper()
	key, err := projectvo.NewKey(raw)
	require.NoError(t, err)
	return key
}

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

	id, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, keyOf(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", id.String())
	assert.Equal(t, "core", finder.key)
}

func TestIDOfOfAnUnknownProjectKeepsTheNotFoundKind(t *testing.T) {
	finder := &fakeFinder{err: fmt.Errorf("%w: core", projectagg.ErrProjectNotFound)}

	_, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, keyOf(t, "core"))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestIDOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")

	_, err := projectids.New(getid.NewHandler(&fakeFinder{err: boom})).IDOf(context.Background(), testTenant, keyOf(t, "core"))

	require.ErrorIs(t, err, boom)
}

func TestIDOfRefusesAnIdThatIsNotOne(t *testing.T) {
	_, err := projectids.New(getid.NewHandler(&fakeFinder{id: "not-an-id"})).IDOf(context.Background(), testTenant, keyOf(t, "core"))

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.ErrorContains(t, err, "cannot be read")
}
