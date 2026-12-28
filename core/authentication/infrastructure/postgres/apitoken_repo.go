package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type APITokenRepo struct {
	db *database.DB
}

var _ repositories.APITokenRepository = (*APITokenRepo)(nil)

func NewAPITokenRepo(db *database.DB) *APITokenRepo {
	return &APITokenRepo{db: db}
}

func (r *APITokenRepo) Save(ctx context.Context, token apitoken.APIToken) error {
	scopes := token.Scopes()
	scopeStrings := make([]string, 0, len(scopes))
	for _, s := range scopes {
		scopeStrings = append(scopeStrings, s.String())
	}
	scopesJSON, err := json.Marshal(scopeStrings)
	if err != nil {
		return fmt.Errorf("marshal scopes: %w", err)
	}

	var expiresAt, lastUsedAt any
	if !token.ExpiresAt().IsZero() {
		expiresAt = token.ExpiresAt()
	}
	if !token.LastUsedAt().IsZero() {
		lastUsedAt = token.LastUsedAt()
	}

	var result sql.Result
	if token.Version() == 0 {
		result, err = r.db.ExecContext(ctx, `
			INSERT INTO iam_api_tokens (
				id, tenant_id, user_id, name, token_hash, token_prefix,
				scopes, created_at, expires_at, last_used_at, is_revoked, version
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT (id) DO NOTHING
		`,
			token.ID().UUID(), token.TenantID().UUID(), token.UserID().UUID(),
			token.Name(), token.TokenHash().String(), token.TokenPrefix(),
			string(scopesJSON), token.CreatedAt(), expiresAt, lastUsedAt, token.IsRevoked(),
		)
	} else {
		result, err = r.db.ExecContext(ctx, `
			UPDATE iam_api_tokens
			SET name = ?, scopes = ?, expires_at = ?, last_used_at = ?, is_revoked = ?, version = version + 1
			WHERE id = ? AND version = ?
		`,
			token.Name(), string(scopesJSON), expiresAt, lastUsedAt, token.IsRevoked(),
			token.ID().UUID(), token.Version(),
		)
	}
	if err != nil {
		return fmt.Errorf("save api token: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save api token: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", apitoken.ErrConcurrentUpdate, token.ID(), token.Version())
	}
	return nil
}

func (r *APITokenRepo) ByID(ctx context.Context, id apitokenvo.APITokenID) (apitoken.APIToken, error) {
	return r.scanOne(ctx, `WHERE id = ?`, id.UUID())
}

func (r *APITokenRepo) ByTokenHash(ctx context.Context, hash apitokenvo.SecretHash) (apitoken.APIToken, error) {
	return r.scanOne(ctx, `WHERE token_hash = ?`, hash.String())
}

func (r *APITokenRepo) scanOne(ctx context.Context, where string, args ...any) (apitoken.APIToken, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, user_id, name, token_hash, token_prefix,
		       scopes, created_at, expires_at, last_used_at, is_revoked, version
		FROM iam_api_tokens
	`+where, args...)
	tok, err := r.scanRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apitoken.APIToken{}, fmt.Errorf("%w", apitoken.ErrNotFound)
		}
		return apitoken.APIToken{}, err
	}
	return tok, nil
}

func (r *APITokenRepo) scanRow(row scanner) (apitoken.APIToken, error) {
	var idVal, tenantIDVal, userIDVal uuid.UUID
	var name, hashRaw, prefix, scopesRaw string
	var createdAt sql.NullTime
	var expiresAt, lastUsedAt sql.NullTime
	var isRevoked bool
	var version int
	if err := row.Scan(&idVal, &tenantIDVal, &userIDVal, &name, &hashRaw, &prefix, &scopesRaw, &createdAt, &expiresAt, &lastUsedAt, &isRevoked, &version); err != nil {
		return apitoken.APIToken{}, fmt.Errorf("scan api token: %w", err)
	}

	tokenID := apitokenvo.NewAPITokenID(idVal)
	tenantID := tenant.NewTenantID(tenantIDVal)
	userID := user.NewUserID(userIDVal)
	hash, err := apitokenvo.NewSecretHash(hashRaw)
	if err != nil {
		return apitoken.APIToken{}, database.Unreadable("api token "+idVal.String(), fmt.Errorf("token hash: %w", err))
	}

	var scopeStrings []string
	if err := json.Unmarshal([]byte(scopesRaw), &scopeStrings); err != nil {
		return apitoken.APIToken{}, database.Unreadable("api token "+idVal.String(), fmt.Errorf("scopes: %w", err))
	}
	scopes := make(apitokenvo.Scopes, 0, len(scopeStrings))
	for _, s := range scopeStrings {
		sc, err := apitokenvo.NewScope(s)
		if err != nil {
			return apitoken.APIToken{}, database.Unreadable("api token "+idVal.String(), fmt.Errorf("scope: %w", err))
		}
		scopes = append(scopes, sc)
	}

	tok, err := apitoken.ReconstituteAPIToken(
		tokenID, tenantID, userID, name, hash, prefix, scopes,
		createdAt.Time, expiresAt.Time, lastUsedAt.Time, isRevoked, version,
	)
	if err != nil {
		return apitoken.APIToken{}, database.Unreadable("api token "+idVal.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return tok, nil
}
