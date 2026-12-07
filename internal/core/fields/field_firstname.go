package fields

const FieldFirstname FieldType = "firstname"

func validateFirstnameField(field *FieldDefinition, value any) (any, string) {
	return validateTextField(field, value)
}
