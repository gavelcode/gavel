package promises

const (
	PromisesDir  = "promises"
	ListDir      = "promises/list"
	BrokenPath   = "promises/broken.yml"
	UntestedPath = "promises/untested.yml"
)

const (
	WeightSerious = "serious"
	WeightNormal  = "normal"
	WeightSmall   = "small"
)

const listSuffix = ".yml"

type Promise struct {
	ID     string `yaml:"id"`
	Says   string `yaml:"says"`
	Weight string `yaml:"weight"`
	Check  string `yaml:"check"`
	Source string `yaml:"source"`
}

type Feature struct {
	Name     string    `yaml:"-"`
	Feature  string    `yaml:"feature"`
	For      string    `yaml:"for"`
	Promises []Promise `yaml:"promises"`
}
