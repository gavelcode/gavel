package architecture

type ViolationID struct {
	value string
}

func NewViolationID(rule, sourcePkg, targetPkg string) ViolationID {
	return ViolationID{value: rule + ":" + sourcePkg + ":" + targetPkg}
}

func (id ViolationID) String() string { return id.value }
