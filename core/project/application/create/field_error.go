package create

type Field string

const (
	FieldTenantID      Field = "tenantID"
	FieldKey           Field = "key"
	FieldName          Field = "name"
	FieldTargetPattern Field = "targetPattern"
	FieldDefaultBranch Field = "defaultBranch"
	FieldLanguages     Field = "languages"
	FieldGate          Field = "gate"
)

type FieldError struct {
	field   Field
	index   int
	cause   error
	message string
}

func (e *FieldError) Error() string { return e.message }

func (e *FieldError) Unwrap() []error { return []error{ErrInvalidCommand, e.cause} }

func (e *FieldError) Field() Field { return e.field }

func (e *FieldError) Index() int { return e.index }

func (e *FieldError) Cause() error { return e.cause }

func fieldError(field Field, index int, cause error, message string) *FieldError {
	return &FieldError{field: field, index: index, cause: cause, message: message}
}
