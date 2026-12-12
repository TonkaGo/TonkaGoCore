package fields

// FieldPassword is a password field: the value is accepted as text
// and stored as given (hashing is the caller's job — e.g. a bundle
// user class); the studio renders it as a masked password input.
const FieldPassword FieldType = "password"

func validatePasswordField(_ *FieldDefinition, value any) (any, string) {
	return validateTextField(nil, value)
}
