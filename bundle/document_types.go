package bundle

import "github.com/TonkaGo/TonkaGoCore/internal/core"

// Document types for document filters, results and writes.
// The element kind and pagination fields are separate concepts.
const (
	DocumentTypeDocument = core.DocumentTypeDocument
	DocumentTypeSnippet  = core.DocumentTypeSnippet
	DocumentTypeLink     = core.DocumentTypeLink
	DocumentTypeFolder   = core.DocumentTypeFolder
	DocumentTypeEmail    = core.DocumentTypeEmail
)
