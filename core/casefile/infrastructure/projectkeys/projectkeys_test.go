package projectkeys_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	keys  map[string]string
	err   error
	asked []string
}

func (f *fakeFinder) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []valueobjects.ProjectID) (map[string]string, error) {
	f.asked = nil
	for _, projectID := range projectIDs {
		f.asked = append(f.asked, projectID.String())
	}
	return f.keys, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { projectkeys.New(nil) })
}

func TestKeysOfAsksTheProjectContextOnceForEveryId(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{keys: map[string]string{first: "core", second: "web"}}
	resolver := projectkeys.New(getkeys.NewHandler(finder))

	keys, err := resolver.KeysOf(context.Background(), testTenant, []string{first, second})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{first: "core", second: "web"}, keys)
	assert.Equal(t, []string{first, second}, finder.asked)
}

func TestKeysOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := projectkeys.New(getkeys.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.KeysOf(context.Background(), testTenant, []string{uuid.NewString()})

	require.ErrorIs(t, err, boom)
}

func TestKeysOfRejectsAnIdThatIsNotAUUID(t *testing.T) {
	resolver := projectkeys.New(getkeys.NewHandler(&fakeFinder{}))

	_, err := resolver.KeysOf(context.Background(), testTenant, []string{"nope"})

	require.ErrorIs(t, err, getkeys.ErrInvalidQuery)
}
