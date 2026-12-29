package get

type ProjectRefView struct {
	ID            string
	Key           string
	Name          string
	DefaultBranch string
	LatestVerdict string
	JudgedByGate  bool
}
