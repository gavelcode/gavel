package testkit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpg "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var (
	once       sync.Once
	sharedDB   *database.DB
	sharedDSN  string
	errStartup error
)

var errRuntimeUnavailable = errors.New("container runtime unavailable")

func skipOrFail(t *testing.T) {
	t.Helper()
	if errors.Is(errStartup, errRuntimeUnavailable) {
		t.Skip("database: " + errStartup.Error())
	}
	t.Fatal("database: " + errStartup.Error())
}

const (
	pgReadyLogOccurrences = 2
	containerStartTimeout = 30 * time.Second

	testIsolationAdvisoryLock = 8723451
)

const (
	schemaOfTheTables = "public"
	ordinaryTable     = "r"
	migrationsTable   = "goose_db_version"
)

const tablesSQL = `
	SELECT quote_ident(c.relname) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = ? AND c.relkind = ? AND c.relname <> ?
	ORDER BY c.relname`

func emptyEveryTable(ctx context.Context, pool *database.DB) error {
	rows, err := pool.QueryContext(ctx, tablesSQL, schemaOfTheTables, ordinaryTable, migrationsTable)
	if err != nil {
		return fmt.Errorf("list tables: %w", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("read table name: %w", err)
		}
		tables = append(tables, name)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("list tables: %w", err)
	}
	if len(tables) == 0 {
		return nil
	}
	if _, err := pool.ExecContext(ctx, "TRUNCATE "+strings.Join(tables, ", ")+" CASCADE"); err != nil {
		return fmt.Errorf("empty the tables: %w", err)
	}
	return nil
}

func TestDB(t *testing.T) *database.DB {
	t.Helper()
	once.Do(initialize)
	if errStartup != nil {
		skipOrFail(t)
	}
	ctx := context.Background()
	conn, err := sharedDB.Conn(ctx)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", testIsolationAdvisoryLock)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, unlockErr := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", testIsolationAdvisoryLock)
		require.NoError(t, unlockErr)
		require.NoError(t, conn.Close())
	})
	require.NoError(t, emptyEveryTable(ctx, sharedDB))
	return sharedDB
}

func TestDSN(t *testing.T) string {
	t.Helper()
	once.Do(initialize)
	if errStartup != nil {
		skipOrFail(t)
	}
	return sharedDSN
}

func OwnDatabaseName(purpose string) string {
	return fmt.Sprintf("%s_%x", purpose, uuid.New().ID())
}

func initialize() {
	sharedDB, sharedDSN, errStartup = StartPostgresContainer(context.Background())
	if errStartup != nil {
		fmt.Fprintf(os.Stderr, "WARN: %v\n", errStartup)
		return
	}
}

func StartPostgresContainer(ctx context.Context) (*database.DB, string, error) {
	container, err := tcpg.Run(ctx,
		"postgres:16-alpine",
		tcpg.WithDatabase("gaveltest"),
		tcpg.WithUsername("gavel"),
		tcpg.WithPassword("gavel"),
		testcontainers.WithReuseByName("gavel-database-test-"+database.MigrationsFingerprint()),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(pgReadyLogOccurrences).
				WithStartupTimeout(containerStartTimeout),
		),
	)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", errRuntimeUnavailable, err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, "", fmt.Errorf("connection string: %w", err)
	}
	pgDB, err := database.Open(ctx, dsn)
	if err != nil {
		return nil, "", fmt.Errorf("open database: %w", err)
	}
	if err := database.Migrate(ctx, pgDB, slog.New(slog.DiscardHandler)); err != nil {
		return nil, "", fmt.Errorf("migrate: %w", err)
	}
	return pgDB, dsn, nil
}
