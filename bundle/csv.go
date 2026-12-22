package bundle

import "github.com/TonkaGo/TonkaGoCore/internal/core"

// CSVText protects a text for a CSV file, so that no spreadsheet runs it as a
// formula. It also covers spreadsheets with another list separator.
func CSVText(text string) string { return core.CSVText(text) }

// CSVValue reads a text that CSVText protected.
func CSVValue(text string) string { return core.CSVValue(text) }
