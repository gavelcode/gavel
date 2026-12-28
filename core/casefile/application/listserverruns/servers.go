package listserverruns

import "context"

type Server struct {
	Address string
	Token   string
}

func (s Server) Configured() bool { return s.Address != "" }

type Servers interface {
	Resolve(ctx context.Context, address, token string) (Server, error)
}
