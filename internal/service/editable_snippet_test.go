package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

type snippetTestDocuments struct {
	DocumentTreeStore
	document *core.Document
	err      error
}

func (s snippetTestDocuments) Get(context.Context, int64) (*core.Document, error) {
	return s.document, s.err
}

func TestSnippetEditableValidation(t *testing.T) {
	row := core.DocumentEditable{
		Name: "promo", Type: core.EditableTypeSnippet,
		Data: json.RawMessage(`{"document_id":"42"}`),
	}
	service := NewDocumentService(snippetTestDocuments{
		document: &core.Document{ID: 42, Type: core.DocumentTypeSnippet, Path: "/snippets/promo"},
	}, nil)
	if err := service.validateSnippetEditables(context.Background(), core.UserAccess{IsAdmin: true}, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}

	service.documents = snippetTestDocuments{document: &core.Document{ID: 42, Type: core.DocumentTypePage, Path: "/page"}}
	if err := service.validateSnippetEditables(context.Background(), core.UserAccess{IsAdmin: true}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("non-snippet target: %v", err)
	}

	service.documents = snippetTestDocuments{err: core.ErrNotFound}
	if err := service.validateSnippetEditables(context.Background(), core.UserAccess{IsAdmin: true}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("lookup failure: %v", err)
	}
}

func TestSnippetEditableValidationRejectsInvalidIDs(t *testing.T) {
	service := NewDocumentService(nil, nil)
	for _, raw := range []string{
		`{"document_id":"0"}`,
		`{"document_id":"01"}`,
		`{"document_id":"../remote"}`,
		`{"document_id":42}`,
		`{"document_id":"42","extra":true}`,
	} {
		row := core.DocumentEditable{Name: "promo", Type: core.EditableTypeSnippet, Data: json.RawMessage(raw)}
		if err := service.validateSnippetEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: expected invalid, got %v", raw, err)
		}
	}
}
