package searchcasefiles

type Match struct {
	ID         string
	CommitSHA  string
	Branch     string
	Outcome    string
	Judged     bool
	ProjectID  string
	ProjectKey string
}
