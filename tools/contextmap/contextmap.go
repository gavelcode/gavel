package contextmap

const (
	MapPath     = ".gavel/context-map.yml"
	DrawingPath = "docs/context-map.md"
)

const (
	KindCore       = "core"
	KindSupporting = "supporting"
	KindGeneric    = "generic"
)

const (
	Plumbing  = "platform"
	pairWidth = 2
)

type Word struct {
	Name    string
	Meaning string
}

type Context struct {
	Name   string
	Kind   string
	Does   string
	Words  []Word
	Shares []string
	Asks   []string
}

type Reopen struct {
	Name string
	Text string
}

type Map struct {
	Contexts []Context
	Reopen   []Reopen
}

func (contextMap Map) context(name string) (Context, bool) {
	for _, candidate := range contextMap.Contexts {
		if candidate.Name == name {
			return candidate, true
		}
	}
	return Context{}, false
}
