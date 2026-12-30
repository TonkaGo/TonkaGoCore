package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type pageDocuments struct {
	documents    *DocumentService
	dependencies *DependenciesService
}

// NewPageDocuments lets a controller manage pages with the system identity.
func NewPageDocuments(documents *DocumentService, dependencies *DependenciesService) site.Documents {
	if documents == nil {
		return nil
	}
	return pageDocuments{documents: documents, dependencies: dependencies}
}

func (p pageDocuments) ByPath(ctx context.Context, path string) (*site.StoredDocument, error) {
	document, err := p.documents.documents.GetByPath(ctx, path)
	if err != nil || document == nil {
		return nil, err
	}
	return &site.StoredDocument{
		ID: document.ID, Path: document.Path, Type: document.Type, Template: document.Template,
		Language: document.Language, Published: document.Published,
	}, nil
}

func (p pageDocuments) Create(ctx context.Context, template, path string, data map[string]any, options ...site.CreateOption) (site.CreatedDocument, error) {
	parentPath, key, collected, err := splitCreatePath(path, options)
	if err != nil {
		return site.CreatedDocument{}, err
	}
	change, err := parseDocumentChange(data)
	if err != nil {
		return site.CreatedDocument{}, err
	}
	parent, err := p.documents.documents.GetByPath(ctx, parentPath)
	if err != nil {
		return site.CreatedDocument{}, fmt.Errorf("create document: %w", err)
	}
	if parent == nil {
		return site.CreatedDocument{}, fmt.Errorf("create document: the parent page %s does not exist", parentPath)
	}
	created, err := pageCreate[core.Document, site.CreatedDocument]{
		find: func(key string) (*core.Document, error) {
			return p.documents.documents.GetByPath(ctx, joinDocumentPath(parentPath, key))
		},
		unique: func() (string, error) {
			base := sanitizeObjectKey(key)
			if base == "" {
				return "", fmt.Errorf("%w: empty key base", core.ErrInvalid)
			}
			return p.documents.uniqueDocumentKey(ctx, parentPath, base)
		},
		create: func(key string) (site.CreatedDocument, error) {
			document, err := p.documents.CreateSystemDocument(ctx, core.NewDocument{
				ParentID: &parent.ID, Key: key, Type: core.DocumentTypeDocument, Template: template,
			})
			if err != nil {
				return site.CreatedDocument{}, err
			}
			if err := p.apply(ctx, &document, change); err != nil {
				// No half-filled page is left behind.
				return site.CreatedDocument{}, errors.Join(fmt.Errorf("fill the page: %w", err), p.documents.documents.Delete(ctx, document.ID))
			}
			return site.CreatedDocument{ID: document.ID, Key: document.Key, Path: document.Path}, nil
		},
		update: func(existing *core.Document) (site.CreatedDocument, error) {
			if existing.Type != core.DocumentTypeDocument || existing.Template != template {
				return site.CreatedDocument{}, fmt.Errorf("the existing document is not a page with the template %s", template)
			}
			return site.CreatedDocument{ID: existing.ID, Key: existing.Key, Path: existing.Path, Updated: true}, p.apply(ctx, existing, change)
		},
	}.run(parentPath, key, collected)
	if err != nil {
		return site.CreatedDocument{}, fmt.Errorf("create document: %w", err)
	}
	if collected.Published {
		if err := p.Publish(ctx, created.ID); err != nil {
			return site.CreatedDocument{}, err
		}
	}
	return created, nil
}

func (p pageDocuments) Update(ctx context.Context, id int64, data map[string]any) error {
	change, err := parseDocumentChange(data)
	if err != nil {
		return err
	}
	document, err := p.get(ctx, id)
	if err == nil {
		err = p.apply(ctx, document, change)
	}
	if err != nil {
		return fmt.Errorf("update document %d: %w", id, err)
	}
	return nil
}

func (p pageDocuments) Publish(ctx context.Context, id int64) error {
	editables, err := p.documents.WorkingEditables(ctx, core.UserAccess{IsAdmin: true}, id)
	if err == nil {
		_, err = p.documents.PublishSystemDocument(ctx, id, editables)
	}
	if err != nil {
		return fmt.Errorf("publish document %d: %w", id, err)
	}
	return nil
}

func (p pageDocuments) Unpublish(ctx context.Context, id int64) error {
	if _, err := p.documents.UnpublishSystemDocument(ctx, id); err != nil {
		return fmt.Errorf("unpublish document %d: %w", id, err)
	}
	return nil
}

func (p pageDocuments) Delete(ctx context.Context, id int64) error {
	document, err := p.get(ctx, id)
	if err != nil {
		return fmt.Errorf("delete document %d: %w", id, err)
	}
	children, err := p.documents.documents.CountChildren(ctx, id)
	if err != nil {
		return fmt.Errorf("delete document %d: %w", id, err)
	}
	if children > 0 {
		return fmt.Errorf("delete document %d: %s has subpages", id, document.Path)
	}
	if err := guardSystemDeletion(ctx, p.dependencies, core.ElementKindDocument, id, document.Path, func() error {
		return p.documents.DeleteSystemDocument(ctx, id)
	}); err != nil {
		return fmt.Errorf("delete document %d: %w", id, err)
	}
	return nil
}

func (p pageDocuments) get(ctx context.Context, id int64) (*core.Document, error) {
	document, err := p.documents.documents.Get(ctx, id)
	if err == nil && document == nil {
		err = core.ErrNotFound
	}
	return document, err
}

// documentChange is the checked data of Create and Update.
type documentChange struct {
	settings  []func(*core.Document)
	editables map[string]*site.Editable // nil removes the editable
}

func parseDocumentChange(data map[string]any) (documentChange, error) {
	change := documentChange{editables: map[string]*site.Editable{}}
	for field, value := range data {
		switch field {
		case "editables":
			editables, ok := value.(map[string]any)
			if !ok {
				return change, errors.New("document field editables must be a map[string]any")
			}
			for name, content := range editables {
				editable, err := editableContent(content)
				if err != nil {
					return change, fmt.Errorf("editable %s: %w", name, err)
				}
				change.editables[name] = editable
			}
		case "nav_hidden":
			hidden, ok := value.(bool)
			if !ok {
				return change, errors.New("document field nav_hidden must be a bool")
			}
			change.settings = append(change.settings, func(d *core.Document) { d.NavHidden = hidden })
		default:
			target, known := documentTextFields[field]
			if !known {
				return change, fmt.Errorf("unknown document field %q", field)
			}
			text, ok := value.(string)
			if !ok && value != nil {
				return change, fmt.Errorf("document field %s must be a text", field)
			}
			change.settings = append(change.settings, func(d *core.Document) { *target(d) = text })
		}
	}
	return change, nil
}

var documentTextFields = map[string]func(*core.Document) *string{
	"seo_title":       func(d *core.Document) *string { return &d.SeoTitle },
	"seo_description": func(d *core.Document) *string { return &d.SeoDescription },
	"nav_name":        func(d *core.Document) *string { return &d.NavName },
	"nav_title":       func(d *core.Document) *string { return &d.NavTitle },
}

// editableContent returns the content with an empty type for plain text: an
// existing editable keeps its type.
func editableContent(value any) (*site.Editable, error) {
	switch content := value.(type) {
	case nil:
		return nil, nil
	case string:
		return &site.Editable{Data: map[string]any{"text": content}}, nil
	case site.HTML:
		return &site.Editable{Type: "wysiwyg", Data: map[string]any{"text": string(content)}}, nil
	case site.Editable:
		if content.Type == "" {
			return nil, errors.New("the type is missing")
		}
		return &content, nil
	}
	return nil, fmt.Errorf("unsupported content %T, use a string, site.HTML or site.Editable", value)
}

// apply writes the settings and merges the editables into the working state.
func (p pageDocuments) apply(ctx context.Context, document *core.Document, change documentChange) error {
	if len(change.settings) > 0 {
		settings := *document
		for _, set := range change.settings {
			set(&settings)
		}
		if _, err := p.documents.UpdateSystemDocumentSettings(ctx, document.ID, settings); err != nil {
			return err
		}
	}
	if len(change.editables) == 0 {
		return nil
	}
	editables, err := p.documents.WorkingEditables(ctx, core.UserAccess{IsAdmin: true}, document.ID)
	if err != nil {
		return err
	}
	for name, content := range change.editables {
		at := slices.IndexFunc(editables, func(editable core.DocumentEditable) bool { return editable.Name == name })
		if content == nil {
			if at >= 0 {
				editables = slices.Delete(editables, at, at+1)
			}
			continue
		}
		data, err := json.Marshal(content.Data)
		if err != nil {
			return fmt.Errorf("editable %s: %w", name, err)
		}
		kind := content.Type
		if at < 0 {
			if kind == "" {
				kind = "input"
			}
			editables = append(editables, core.DocumentEditable{Name: name, Type: kind, Data: data})
			continue
		}
		if kind == "" {
			kind = editables[at].Type
		}
		editables[at].Type, editables[at].Data = kind, data
	}
	_, err = p.documents.SaveSystemEditables(ctx, document.ID, editables)
	return err
}
