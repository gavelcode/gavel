//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func ownDatabase(t *testing.T, purpose string) (string, *database.DB) {
	t.Helper()
	ctx := context.Background()
	sharedDSN := testkit.TestDSN(t)
	admin, err := database.Open(ctx, sharedDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })

	name := testkit.OwnDatabaseName(purpose)
	_, err = admin.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	dsn := strings.Replace(sharedDSN, "/gaveltest?", "/"+name+"?", 1)
	require.NotEqual(t, sharedDSN, dsn, "the database of the tests must be named gaveltest")

	own, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, own.Close())
		_, dropErr := admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, dropErr)
	})
	return dsn, own
}

func restoreDump(t *testing.T, dsn, dump string) {
	t.Helper()
	loader, err := database.Open(context.Background(), dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, loader.Close()) }()
	_, err = loader.DB.ExecContext(context.Background(), dump)
	require.NoError(t, err, "restore the dump")
}

func answerOf(t *testing.T, url string, cookie *http.Cookie, bearer string, into any) {
	t.Helper()
	status, body := sendJSON(t, http.MethodGet, url, "", cookie, bearer)
	require.Equal(t, http.StatusOK, status, "GET %s: %s", url, body)
	require.NoError(t, json.Unmarshal(body, into), "GET %s: %s", url, body)
}
