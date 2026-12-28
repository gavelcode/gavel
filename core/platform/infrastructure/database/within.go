package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type transactionKey struct{}

func Within(ctx context.Context, pool *DB, work func(ctx context.Context, transaction *Tx) error) (err error) {
	if joined, found := ctx.Value(transactionKey{}).(*Tx); found {
		return work(ctx, joined)
	}
	transaction, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back the transaction: %w", rollbackErr))
		}
	}()

	if err := work(context.WithValue(ctx, transactionKey{}, transaction), transaction); err != nil {
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
