package database

import (
	"context"
	"fmt"
)

type transactionKey struct{}

func Within(ctx context.Context, pool *DB, work func(ctx context.Context, transaction *Tx) error) error {
	if joined, found := ctx.Value(transactionKey{}).(*Tx); found {
		return work(ctx, joined)
	}
	transaction, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	if err := work(context.WithValue(ctx, transactionKey{}, transaction), transaction); err != nil {
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
