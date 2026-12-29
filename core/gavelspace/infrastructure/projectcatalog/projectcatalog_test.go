package projectcatalog_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectcatalog"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	"github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	"github.com/usegavel/gavel/core/project/application/getid"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ registerproject.Projects = (*projectcatalog.Resolver)(nil)
	_ declare.Projects         = (*projectcatalog.Resolver)(nil)

	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	otherTenant = tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fakeProjects struct {
	idByKey map[string]string
	err     error
	asked   []tenant.TenantID
}

func (f *fakeProjects) KeysOf(_ context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	f.asked = append(f.asked, tenantID)
	if f.err != nil {
		return nil, f.err
	}
	keys := map[string]string{}
	for _, id := range projectIDs {
		for key, known := range f.idByKey {
			if known == id.String() && tenantID.Equal(testTenant) {
				keys[id.String()] = key
			}
		}
	}
	return keys, nil
}

func (f *fakeProjects) IDOf(_ context.Context, tenantID tenant.TenantID, key string) (string, error) {
	f.asked = append(f.asked, tenantID)
	if f.err != nil {
		return "", f.err
	}
	id, ok := f.idByKey[key]
	if !ok || !tenantID.Equal(testTenant) {
		return "", fmt.Errorf("%w: %s", failure.New("project not found", failure.NotFound), key)
	}
	return id, nil
}

func resolver(projects *fakeProjects) *projectcatalog.Resolver {
	return projectcatalog.New(getkeys.NewHandler(projects), getid.NewHandler(projects))
}

func TestNewPanicsWithoutTheHandlers(t *testing.T) {
	projects := &fakeProjects{}
	assert.Panics(t, func() { projectcatalog.New(nil, getid.NewHandler(projects)) })
	assert.Panics(t, func() { projectcatalog.New(getkeys.NewHandler(projects), nil) })
}

func TestExistsSaysYesOnlyForAProjectOfTheOrganization(t *testing.T) {
	known := uuid.New()
	projects := &fakeProjects{idByKey: map[string]string{"core": known.String()}}
	catalog := resolver(projects)

	mine, err := catalog.Exists(context.Background(), testTenant, projectvo.NewProjectID(known))
	require.NoError(t, err)
	assert.True(t, mine)

	theirs, err := catalog.Exists(context.Background(), otherTenant, projectvo.NewProjectID(known))
	require.NoError(t, err)
	assert.False(t, theirs, "a project of another organization does not exist for this one")

	missing, err := catalog.Exists(context.Background(), testTenant, projectvo.NewProjectID(uuid.New()))
	require.NoError(t, err)
	assert.False(t, missing)
}

func TestExistsSaysWhyItCouldNotAsk(t *testing.T) {
	projects := &fakeProjects{err: errors.New("db down")}

	_, err := resolver(projects).Exists(context.Background(), testTenant, projectvo.NewProjectID(uuid.New()))

	require.ErrorContains(t, err, "db down")
}

func TestIDsOfAnswersForTheKeysThatExistAndLeavesOutTheRest(t *testing.T) {
	known := uuid.New()
	projects := &fakeProjects{idByKey: map[string]string{"core": known.String()}}
	core, ghost := mustKey(t, "core"), mustKey(t, "ghost")

	found, err := resolver(projects).IDsOf(context.Background(), testTenant, []projectvo.Key{core, ghost})

	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, known.String(), found["core"].String())
}

func TestIDsOfDoesNotShowTheProjectsOfAnotherOrganization(t *testing.T) {
	projects := &fakeProjects{idByKey: map[string]string{"core": uuid.NewString()}}

	found, err := resolver(projects).IDsOf(context.Background(), otherTenant, []projectvo.Key{mustKey(t, "core")})

	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestIDsOfSaysWhyItCouldNotAsk(t *testing.T) {
	projects := &fakeProjects{err: errors.New("db down")}

	_, err := resolver(projects).IDsOf(context.Background(), testTenant, []projectvo.Key{mustKey(t, "core")})

	require.ErrorContains(t, err, "db down")
}

func mustKey(t *testing.T, value string) projectvo.Key {
	t.Helper()
	key, err := projectvo.NewKey(value)
	require.NoError(t, err)
	return key
}

func TestIDsOfAProjectStoredWithAnIdThatIsNotOneIsAFaultOfTheServer(t *testing.T) {
	projects := &fakeProjects{idByKey: map[string]string{"core": "p-1"}}
	key, err := projectvo.NewKey("core")
	require.NoError(t, err)

	_, err = resolver(projects).IDsOf(context.Background(), testTenant, []projectvo.Key{key})

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}
