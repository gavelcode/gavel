package judgeworkspace

type verbatim struct{ cause error }

func (e verbatim) Error() string { return e.cause.Error() }

func (e verbatim) Unwrap() error { return e.cause }

func asItIs(err error) error { return verbatim{cause: err} }
