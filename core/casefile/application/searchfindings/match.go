package searchfindings

type Match struct {
	ID         string
	RuleID     string
	FilePath   string
	Line       int
	CaseFileID string
	ProjectID  string
	ProjectKey string
}
