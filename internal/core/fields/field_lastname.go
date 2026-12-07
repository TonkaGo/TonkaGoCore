package fields

const FieldLastname FieldType = "lastname"

func validateLastnameField(field *FieldDefinition, value any) (any, string) {
	return validateTextField(field, value)
}
