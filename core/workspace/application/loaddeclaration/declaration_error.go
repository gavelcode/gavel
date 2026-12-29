package loaddeclaration

type DeclarationError struct {
	path  string
	cause error
}

func NewDeclarationError(path string, cause error) *DeclarationError {
	return &DeclarationError{path: path, cause: cause}
}

func (e *DeclarationError) Error() string { return e.cause.Error() }

func (e *DeclarationError) Unwrap() error { return e.cause }

func (e *DeclarationError) Path() string { return e.path }
