package preparegate

const (
	FromServer    = "server"
	FromGavelYaml = "gavel.yaml"
)

type ProjectGate struct {
	ProjectName string
	From        string
}

type Result struct {
	Gates []ProjectGate
}
