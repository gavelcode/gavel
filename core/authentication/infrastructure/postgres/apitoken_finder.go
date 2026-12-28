package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

var _ listmytokens.Finder = (*APITokenFinder)(nil)

type APITokenFinder struct {
	db *database.DB
}

func NewAPITokenFinder(db *database.DB) *APITokenFinder {
	return &APITokenFinder{db: db}
}

func (f *APITokenFinder) ListOfUser(ctx context.Context, userID user.UserID, limit, offset int) ([]listmytokens.TokenRecord, int, error) {
	var records []listmytokens.TokenRecord
	var total int
	err := database.ReadInOneView(ctx, f.db, "the tokens of user "+userID.String(), func(transaction *database.Tx) error {
		var err error
		records, total, err = listTokensIn(ctx, transaction, userID, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list the tokens of the user: %w", err)
	}
	return records, total, nil
}

func listTokensIn(ctx context.Context, transaction *database.Tx, userID user.UserID, limit, offset int) (records []listmytokens.TokenRecord, total int, err error) {
	if err := transaction.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_api_tokens WHERE user_id = ?`, userID.UUID()).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tokens of user: %w", err)
	}

	rows, err := transaction.QueryContext(ctx, `
		SELECT id, name, token_prefix, scopes, created_at, expires_at, last_used_at, is_revoked
		FROM iam_api_tokens
		WHERE user_id = ?
		ORDER BY created_at DESC, id
		LIMIT ? OFFSET ?
	`, userID.UUID(), limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list tokens of user: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			records, total, err = nil, 0, fmt.Errorf("close tokens of user: %w", closeErr)
		}
	}()

	records = []listmytokens.TokenRecord{}
	for rows.Next() {
		record, err := scanTokenRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read tokens of user: %w", err)
	}
	return records, total, nil
}

func scanTokenRecord(row scanner) (listmytokens.TokenRecord, error) {
	var tokenID, name, prefix, scopesRaw string
	var createdAt, expiresAt, lastUsedAt sql.NullTime
	var revoked bool
	if err := row.Scan(&tokenID, &name, &prefix, &scopesRaw, &createdAt, &expiresAt, &lastUsedAt, &revoked); err != nil {
		return listmytokens.TokenRecord{}, fmt.Errorf("scan token of user: %w", err)
	}
	var scopes []string
	if err := json.Unmarshal([]byte(scopesRaw), &scopes); err != nil {
		return listmytokens.TokenRecord{}, database.Unreadable("api token "+tokenID, fmt.Errorf("scopes: %w", err))
	}
	return listmytokens.TokenRecord{
		ID:         tokenID,
		Name:       name,
		Prefix:     prefix,
		Scopes:     scopes,
		CreatedAt:  createdAt.Time,
		LastUsedAt: lastUsedAt.Time,
		ExpiresAt:  expiresAt.Time,
		Revoked:    revoked,
	}, nil
}
