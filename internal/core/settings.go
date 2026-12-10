package core

import "encoding/json"

// Setting is one system setting row (settings table).
type Setting struct {
	Key   string
	Value json.RawMessage
}

// Translation is one text in a translation domain.
type Translation struct {
	Domain   string
	Key      string
	Language string
	Text     string
}
