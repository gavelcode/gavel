package resolveserver

type Query struct {
	workspace string
	address   string
	token     string
}

func NewQuery(workspace, address, token string) (Query, error) {
	return Query{workspace: workspace, address: address, token: token}, nil
}

func (q Query) Workspace() string { return q.workspace }
func (q Query) Address() string   { return q.address }
func (q Query) Token() string     { return q.token }
