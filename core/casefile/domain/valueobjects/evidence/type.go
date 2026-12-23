package evidence

type Type struct {
	value string
}

var (
	TypeSourceCode   = Type{value: "source_code"}
	TypeSecurity     = Type{value: "security"}
	TypeSupplyChain  = Type{value: "supply_chain"}
	TypeCoverage     = Type{value: "coverage"}
	TypeArchitecture = Type{value: "architecture"}
	TypeAnalysis     = Type{value: "analysis"}
)

func (t Type) String() string {
	return t.value
}

func (t Type) Equal(other Type) bool {
	return t.value == other.value
}
