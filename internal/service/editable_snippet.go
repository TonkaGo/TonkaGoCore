package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/tonkago/tonkago/internal/core"
)

func (s *DocumentService) validateSnippetEditables(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	for _, editable := range editables {
		if editable.Type != core.EditableTypeSnippet {
			continue
		}
		id, err := core.EditableReferenceID(editable.Data, "document_id")
		if err != nil {
			return fmt.Errorf("%w: snippet %q: %v", core.ErrInvalid, editable.Name, err)
		}
		if id == "" {
			continue
		}
		documentID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return fmt.Errorf("%w: snippet %q: invalid document ID", core.ErrInvalid, editable.Name)
		}
		document, err := s.documents.Get(ctx, documentID)
		if err != nil {
			return fmt.Errorf("load snippet document: %w", err)
		}
		if document == nil || document.Type != core.DocumentTypeSnippet {
			return fmt.Errorf("%w: snippet %q muss auf ein vorhandenes Snippet zeigen", core.ErrInvalid, editable.Name)
		}
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
			return err
		}
	}
	return nil
}
