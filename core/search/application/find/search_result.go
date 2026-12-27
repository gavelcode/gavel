package find

type Kind string

const (
	KindProject  Kind = "project"
	KindCaseFile Kind = "casefile"
	KindFinding  Kind = "finding"
)

type SearchResult struct {
	Type       Kind
	ID         string
	Title      string
	Subtitle   string
	ProjectKey string
	CaseFileID string
}
