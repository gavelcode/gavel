package listfindings

type Filters struct {
	ProjectID   string
	CaseFileID  string
	Tool        string
	Severity    string
	Status      string
	FilePath    string
	Fingerprint string
	Gavelspace  string
	ProjectIDs  []string
}
