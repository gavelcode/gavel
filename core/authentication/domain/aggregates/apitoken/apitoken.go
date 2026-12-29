package apitoken

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/event"
)

type APIToken struct {
	id          apitokenvo.APITokenID
	tenantID    tenant.TenantID
	userID      user.UserID
	name        apitokenvo.Name
	tokenHash   apitokenvo.SecretHash
	tokenPrefix string
	scopes      apitokenvo.Scopes
	createdAt   time.Time
	expiresAt   time.Time
	lastUsedAt  time.Time
	isRevoked   bool
	version     int
	events      []event.DomainEvent
}

func NewAPIToken(
	secret apitokenvo.Secret,
	tenantID tenant.TenantID,
	userID user.UserID,
	name apitokenvo.Name,
	scopes apitokenvo.Scopes,
	createdAt time.Time,
	expiresAt time.Time,
) (APIToken, error) {
	if secret.IsZero() {
		return APIToken{}, fmt.Errorf("%w: a token needs its secret", apitokenvo.ErrInvalid)
	}
	if tenantID.IsZero() || userID.IsZero() {
		return APIToken{}, fmt.Errorf("%w: a token belongs to a tenant and a user", apitokenvo.ErrInvalid)
	}
	if err := validateAPITokenFields(name, scopes, createdAt, expiresAt); err != nil {
		return APIToken{}, err
	}
	apiTokenID := apitokenvo.NewAPITokenID(uuid.New())
	hash := apitokenvo.HashSecret(secret)
	scopeCopy := make(apitokenvo.Scopes, len(scopes))
	copy(scopeCopy, scopes)
	return APIToken{
		id:          apiTokenID,
		tenantID:    tenantID,
		userID:      userID,
		name:        name,
		tokenHash:   hash,
		tokenPrefix: secret.Prefix(),
		scopes:      scopeCopy,
		createdAt:   createdAt,
		expiresAt:   expiresAt,
		events:      []event.DomainEvent{NewIssued(apiTokenID, tenantID, userID, name, createdAt)},
	}, nil
}

func ReconstituteAPIToken(
	apiTokenID apitokenvo.APITokenID,
	tenantID tenant.TenantID,
	userID user.UserID,
	name string,
	tokenHash apitokenvo.SecretHash,
	tokenPrefix string,
	scopes apitokenvo.Scopes,
	createdAt time.Time,
	expiresAt time.Time,
	lastUsedAt time.Time,
	isRevoked bool,
	version int,
) (APIToken, error) {
	if version < 1 {
		return APIToken{}, fmt.Errorf("%w: a stored token has a version of at least 1, got %d", apitokenvo.ErrInvalid, version)
	}
	if strings.TrimSpace(tokenPrefix) == "" {
		return APIToken{}, fmt.Errorf("%w: tokenPrefix must not be empty", apitokenvo.ErrInvalid)
	}
	nameVO, err := apitokenvo.NewName(name)
	if err != nil {
		return APIToken{}, fmt.Errorf("naming a stored token: %w", err)
	}
	if err := validateAPITokenFields(nameVO, scopes, createdAt, expiresAt); err != nil {
		return APIToken{}, err
	}
	scopeCopy := make(apitokenvo.Scopes, len(scopes))
	copy(scopeCopy, scopes)
	return APIToken{
		id:          apiTokenID,
		tenantID:    tenantID,
		userID:      userID,
		name:        nameVO,
		tokenHash:   tokenHash,
		tokenPrefix: tokenPrefix,
		scopes:      scopeCopy,
		createdAt:   createdAt,
		expiresAt:   expiresAt,
		lastUsedAt:  lastUsedAt,
		isRevoked:   isRevoked,
		version:     version,
	}, nil
}

func validateAPITokenFields(name apitokenvo.Name, scopes apitokenvo.Scopes, createdAt, expiresAt time.Time) error {
	if name.IsZero() {
		return fmt.Errorf("%w: name must not be empty", apitokenvo.ErrInvalid)
	}
	if len(scopes) == 0 {
		return fmt.Errorf("%w: scopes must not be empty", apitokenvo.ErrInvalid)
	}
	if createdAt.IsZero() {
		return fmt.Errorf("%w: createdAt must not be zero", apitokenvo.ErrInvalid)
	}
	if !expiresAt.IsZero() && !expiresAt.After(createdAt) {
		return fmt.Errorf("%w: expiresAt must be zero (never expires) or strictly after createdAt", apitokenvo.ErrInvalid)
	}
	return nil
}

func (token *APIToken) ID() apitokenvo.APITokenID        { return token.id }
func (token *APIToken) TenantID() tenant.TenantID        { return token.tenantID }
func (token *APIToken) UserID() user.UserID              { return token.userID }
func (token *APIToken) Name() string                     { return token.name.String() }
func (token *APIToken) TokenHash() apitokenvo.SecretHash { return token.tokenHash }
func (token *APIToken) TokenPrefix() string              { return token.tokenPrefix }

func (token *APIToken) Scopes() apitokenvo.Scopes {
	copied := make(apitokenvo.Scopes, len(token.scopes))
	copy(copied, token.scopes)
	return copied
}

func (token *APIToken) CreatedAt() time.Time  { return token.createdAt }
func (token *APIToken) ExpiresAt() time.Time  { return token.expiresAt }
func (token *APIToken) LastUsedAt() time.Time { return token.lastUsedAt }
func (token *APIToken) IsRevoked() bool       { return token.isRevoked }
func (token *APIToken) Version() int          { return token.version }

func (token *APIToken) Validity() apitokenvo.Validity {
	return apitokenvo.NewValidity(token.expiresAt, token.isRevoked)
}

func (token *APIToken) IsExpired(referenceTime time.Time) bool {
	return token.Validity().HasEnded(referenceTime)
}

func (token *APIToken) HasScope(s apitokenvo.Scope) bool {
	return token.scopes.Contains(s)
}

const UseRecordInterval = time.Hour

func (token *APIToken) RecordUse(usedAt time.Time) (bool, error) {
	if usedAt.IsZero() {
		return false, fmt.Errorf("%w: usage timestamp must not be zero", apitokenvo.ErrInvalid)
	}
	if token.isRevoked {
		return false, nil
	}
	if !token.lastUsedAt.IsZero() && usedAt.Before(token.lastUsedAt.Add(UseRecordInterval)) {
		return false, nil
	}
	token.lastUsedAt = usedAt
	return true, nil
}

func (token *APIToken) Revoke(occurredAt time.Time) error {
	if token.isRevoked {
		return apitokenvo.ErrAlreadyRevoked
	}
	if occurredAt.IsZero() {
		return fmt.Errorf("%w: occurredAt must not be zero", apitokenvo.ErrInvalid)
	}
	token.isRevoked = true
	token.events = append(token.events, NewRevoked(token.id, occurredAt))
	return nil
}

func (token *APIToken) Events() []event.DomainEvent {
	copied := make([]event.DomainEvent, len(token.events))
	copy(copied, token.events)
	return copied
}

func (token *APIToken) ClearEvents() {
	token.events = nil
}
