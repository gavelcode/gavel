package affectedtargets

import "context"

type Finder interface {
	FindAffectedTargets(ctx context.Context, workspace string, files []string, scope string) (targets []string, incomplete string, err error)
}
