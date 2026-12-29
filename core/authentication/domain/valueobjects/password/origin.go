package password

type Origin struct {
	kind originKind
}

type originKind int

const (
	originUnset originKind = iota
	originTemporary
	originChosen
)

func TemporaryOrigin() Origin { return Origin{kind: originTemporary} }

func ChosenOrigin() Origin { return Origin{kind: originChosen} }

func (o Origin) MustBeChanged() bool { return o.kind == originTemporary }

func (o Origin) IsZero() bool { return o.kind == originUnset }

func (o Origin) Equal(other Origin) bool { return o.kind == other.kind }
