package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func ReadInOneView(ctx context.Context, pool *DB, what string, read func(transaction *Tx) error) (err error) {
	oneView := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	transaction, err := pool.BeginTx(ctx, oneView)
	if err != nil {
		return fmt.Errorf("begin read of %s: %w", what, err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("end the read of %s: %w", what, rollbackErr))
		}
	}()

	return read(transaction)
}
