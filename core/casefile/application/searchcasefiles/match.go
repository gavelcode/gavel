package searchcasefiles

type Match struct {
	ID         string
	CommitSHA  string
	Branch     string
	Outcome    string
	ProjectID  string
	ProjectKey string
}
