package architecture

type ViolationID struct {
	value string
}

func NewViolationID(rule, sourcePkg, targetPkg string, layers Layers) ViolationID {
	if layers.AreStated() {
		return ViolationID{value: rule + ":" + sourcePkg + "->" + targetPkg}
	}
	return ViolationID{value: rule + ":" + sourcePkg + ":" + targetPkg}
}

func (id ViolationID) String() string { return id.value }
