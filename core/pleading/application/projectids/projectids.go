package projectids

import "context"

type ProjectIDs interface {
	IDOf(ctx context.Context, tenantID, key string) (string, error)
}
