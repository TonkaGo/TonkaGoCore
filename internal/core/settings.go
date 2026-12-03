package core

import "encoding/json"

// Setting is one system setting row (settings table).
type Setting struct {
	Key   string
	Value json.RawMessage
}

// Translation is one shared translation text (translations table, §5.6).
type Translation struct {
	Key      string
	Language string
	Text     string
}
