package api

import (
	"time"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func userSummaryOf(id, email, displayName, role string, isActive, pending bool, createdAt time.Time) gen.UserSummary {
	return gen.UserSummary{
		Id:          httpx.ParseUUIDOrZero(id),
		Email:       email,
		DisplayName: displayName,
		Role:        gen.UserSummaryRole(role),
		IsActive:    isActive,
		Pending:     pending,
		CreatedAt:   createdAt,
	}
}
