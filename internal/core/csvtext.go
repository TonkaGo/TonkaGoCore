package core

import "strings"

// CSVText protects a text for a CSV file: a spreadsheet must not run it as a
// formula. An apostrophe goes before a leading =, +, -, @, tab or carriage
// return. A spreadsheet with another list separator splits the text itself, so
// the same applies after a comma, semicolon, tab or line break. There only an
// equals sign counts on its own; the others need a function call, a DDE command
// or a reference to a sheet, because lists, negative numbers and names with @
// are common inside texts. CSVValue reverses it.
func CSVText(text string) string {
	var out strings.Builder
	written := 0
	for start := 0; start < len(text); {
		end := len(text)
		if next := strings.IndexAny(text[start:], ",;\t\r\n"); next >= 0 {
			end = start + next
		}
		if startsFormula(text, start, end) {
			out.WriteString(text[written:start])
			out.WriteByte('\'')
			written = start
		}
		start = end + 1
	}
	if written == 0 && out.Len() == 0 {
		return text
	}
	out.WriteString(text[written:])
	return out.String()
}

// CSVValue removes the apostrophes that CSVText added.
func CSVValue(text string) string {
	if !strings.Contains(text, "'") {
		return text
	}
	var out strings.Builder
	written := 0
	for start := 0; start < len(text); {
		end := len(text)
		if next := strings.IndexAny(text[start:], ",;\t\r\n"); next >= 0 {
			end = start + next
		}
		if text[start] == '\'' && startsFormula(text, start, end) {
			out.WriteString(text[written:start])
			written = start + 1
		}
		start = end + 1
	}
	out.WriteString(text[written:])
	return out.String()
}

// startsFormula checks the part of a text between two separators. Apostrophes,
// quotation marks and spaces before the sign do not count: a spreadsheet may
// remove them, and CSVValue stays exact.
func startsFormula(text string, start, end int) bool {
	part := strings.TrimLeft(text[start:end], "'\" ")
	if part == "" {
		// A tab or carriage return at the start of the whole text.
		return start == 0 && end < len(text) && (text[end] == '\t' || text[end] == '\r') && strings.Trim(text[:end], "'") == ""
	}
	switch part[0] {
	case '=':
		return true
	case '+', '-', '@':
		return start == 0 || strings.Contains(part, "|") || calls(part)
	}
	return false
}

// calls finds a name directly before an opening bracket, or an exclamation
// mark directly before a cell.
func calls(part string) bool {
	letter := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' }
	for i := 1; i < len(part); i++ {
		if part[i] == '(' && letter(part[i-1]) || part[i-1] == '!' && (letter(part[i]) || part[i] == '$') {
			return true
		}
	}
	return false
}
