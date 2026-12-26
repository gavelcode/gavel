package user

type PasswordChange struct {
	required bool
}

var (
	PasswordChangeRequired    = PasswordChange{required: true}
	PasswordChangeNotRequired = PasswordChange{}
)

func NewPasswordChange(required bool) PasswordChange {
	if required {
		return PasswordChangeRequired
	}
	return PasswordChangeNotRequired
}

func (change PasswordChange) IsRequired() bool { return change.required }

func (change PasswordChange) Equal(other PasswordChange) bool {
	return change.required == other.required
}
