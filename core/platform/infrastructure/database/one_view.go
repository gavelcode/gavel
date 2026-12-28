package database

import (
	"context"
	"database/sql"
	"fmt"
)

func ReadInOneView(ctx context.Context, db *DB, what string, read func(transaction *Tx) error) error {
	oneView := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	transaction, err := db.BeginTx(ctx, oneView)
	if err != nil {
		return fmt.Errorf("begin read of %s: %w", what, err)
	}
	defer func() { _ = transaction.Rollback() }()

	return read(transaction)
}
