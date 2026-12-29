package preparegate

const (
	FromServer    = "server"
	FromGavelYaml = "gavel.yaml"
	FromNone      = "none"
)

type ProjectGate struct {
	ProjectName string
	From        string
	Rules       int
}

type Result struct {
	Gates []ProjectGate
}
