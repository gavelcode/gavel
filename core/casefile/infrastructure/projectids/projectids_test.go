package projectids_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/getid"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = func() tenant.TenantID {
	id, err := tenant.ParseTenantID("22222222-2222-2222-2222-222222222222")
	if err != nil {
		panic(err)
	}
	return id
}()

func key(t *testing.T, text string) projectvo.Key {
	t.Helper()
	parsed, err := projectvo.NewKey(text)
	require.NoError(t, err)
	return parsed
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

	id, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, key(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", id.String())
	assert.Equal(t, "core", finder.key)
}

func TestIDOfOfAnUnknownProjectKeepsTheNotFoundKind(t *testing.T) {
	finder := &fakeFinder{err: fmt.Errorf("%w: core", projectagg.ErrProjectNotFound)}

	_, err := projectids.New(getid.NewHandler(finder)).IDOf(context.Background(), testTenant, key(t, "core"))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestIDOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")

	_, err := projectids.New(getid.NewHandler(&fakeFinder{err: boom})).IDOf(context.Background(), testTenant, key(t, "core"))

	require.ErrorIs(t, err, boom)
}

func TestIDOfRejectsAnEmptyKey(t *testing.T) {
	_, err := projectids.New(getid.NewHandler(&fakeFinder{})).IDOf(context.Background(), testTenant, projectvo.Key{})

	require.ErrorIs(t, err, getid.ErrInvalidQuery)
}

func TestIDOfRefusesAnAnswerThatIsNotAnId(t *testing.T) {
	_, err := projectids.New(getid.NewHandler(&fakeFinder{id: "not-an-id"})).IDOf(context.Background(), testTenant, key(t, "core"))

	require.ErrorContains(t, err, "is not an id")
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.ErrorContains(t, err, "cannot be read")
}
