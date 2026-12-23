package reportchecks

import "context"

const (
	ConclusionSuccess = "success"
	ConclusionFailure = "failure"
)

type Level string

const (
	LevelNotice  Level = "notice"
	LevelWarning Level = "warning"
	LevelFailure Level = "failure"
)

type Annotation struct {
	Path      string
	StartLine int
	EndLine   int
	Level     Level
	Title     string
	Message   string
}

type CheckRun struct {
	Name        string
	HeadSHA     string
	Conclusion  string
	Title       string
	Summary     string
	Annotations []Annotation
}

type Published struct {
	CheckRunID int64
	URL        string
}

type Publisher interface {
	Publish(ctx context.Context, checkRun CheckRun) (Published, error)
	UpsertComment(ctx context.Context, prNumber int, body string) error
}
