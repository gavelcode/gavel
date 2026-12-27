package analyzetarget

import "context"

type TargetAnalyzer interface {
	Analyze(ctx context.Context, workspace, target string, languages []string) (Analysis, error)
}
