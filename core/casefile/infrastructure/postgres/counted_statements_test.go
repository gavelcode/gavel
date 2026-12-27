package postgres_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

type countingConnector struct {
	inner      driver.Connector
	statements *atomic.Int64
}

func (c countingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	return &countingConn{Conn: conn, statements: c.statements}, nil
}

func (c countingConnector) Driver() driver.Driver { return c.inner.Driver() }

type countingConn struct {
	driver.Conn
	statements *atomic.Int64
}

func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.statements.Add(1)
	rows, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	return rows, nil
}

func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.statements.Add(1)
	result, err := c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("exec: %w", err)
	}
	return result, nil
}

func (c *countingConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	began, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	return began, nil
}

func (c *countingConn) CheckNamedValue(value *driver.NamedValue) error {
	if err := c.Conn.(driver.NamedValueChecker).CheckNamedValue(value); err != nil {
		return fmt.Errorf("check a value: %w", err)
	}
	return nil
}

func (c *countingConn) Ping(ctx context.Context) error {
	if err := c.Conn.(driver.Pinger).Ping(ctx); err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	return nil
}

func (c *countingConn) ResetSession(ctx context.Context) error {
	if err := c.Conn.(driver.SessionResetter).ResetSession(ctx); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	return nil
}

func countedDatabase(t *testing.T) (*dbpkg.DB, *atomic.Int64) {
	t.Helper()
	config, err := pgx.ParseConfig(testkit.TestDSN(t))
	require.NoError(t, err)
	connector := stdlib.GetConnector(*config)
	statements := &atomic.Int64{}
	counted := sql.OpenDB(countingConnector{inner: connector, statements: statements})
	t.Cleanup(func() { require.NoError(t, counted.Close()) })
	return dbpkg.NewDB(counted, "postgres"), statements
}
