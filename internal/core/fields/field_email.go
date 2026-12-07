package fields

import "net/mail"

const FieldEmail FieldType = "email"

func validateEmailField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	address, err := mail.ParseAddress(text)
	if err != nil || address.Address != text {
		return nil, "type"
	}
	return text, ""
}
