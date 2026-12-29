package loaddeclaration

type FileError struct {
	section string
	cause   error
}

func NewFileError(section string, cause error) *FileError {
	return &FileError{section: section, cause: cause}
}

func (e *FileError) Error() string { return e.section + ": " + e.cause.Error() }

func (e *FileError) Unwrap() error { return e.cause }

func (e *FileError) Section() string { return e.section }
