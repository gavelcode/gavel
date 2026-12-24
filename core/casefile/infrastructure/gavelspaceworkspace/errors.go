package gavelspaceworkspace

type gavelspaceError struct {
	cause error
}

func (e gavelspaceError) Error() string { return e.cause.Error() }

func (e gavelspaceError) Unwrap() error { return e.cause }
