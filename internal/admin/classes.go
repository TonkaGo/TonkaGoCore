package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/core/fields"
	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
)

// classRow is the template view of one class.
type classRow struct {
	ID         int64
	Name       string
	FieldCount int
}

// fieldRow is the template view of one field definition.
type fieldRow struct {
	Name      string
	Type      string
	Required  bool
	Localized bool
	Options   string
}

// requireUser loads the current user and their access. It redirects to the
// login page when the session has no user, destroys stale sessions and
// answers 500 on internal errors.
func requireUser(state *service.AppState, w http.ResponseWriter, r *http.Request) (core.UserAccess, bool) {
	if !state.Sessions.Exists(r.Context(), sessionUserID) {
		redirect(w, r, "/admin/login")
		return core.UserAccess{}, false
	}
	userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
	user, err := state.Auth.FindUser(r.Context(), userID)
	if err != nil {
		internalError(w, r, err)
		return core.UserAccess{}, false
	}
	if user == nil {
		if err := state.Sessions.Destroy(r.Context()); err != nil {
			internalError(w, r, err)
			return core.UserAccess{}, false
		}
		redirect(w, r, "/admin/login")
		return core.UserAccess{}, false
	}
	access, err := state.Auth.Access(r.Context(), userID)
	if err != nil {
		internalError(w, r, err)
		return core.UserAccess{}, false
	}
	return access, true
}

// uiMessage maps expected service errors to German UI messages; it returns
// an empty string after answering 500 for unexpected errors.
func uiMessage(w http.ResponseWriter, r *http.Request, err error) string {
	switch {
	case errors.Is(err, core.ErrForbidden):
		return "Keine Berechtigung dafür."
	case errors.Is(err, core.ErrConflict):
		return "Konflikt: Der Knoten existiert bereits oder hat untergeordnete Knoten."
	case errors.Is(err, core.ErrNotFound):
		return "Nicht gefunden."
	default:
		var schemaErr *fields.SchemaError
		if errors.As(err, &schemaErr) {
			return "Ungültige Definition: " + schemaErr.Error()
		}
		internalError(w, r, err)
		return ""
	}
}

// classRows builds the list view of classes.
func classRows(state *service.AppState, w http.ResponseWriter, r *http.Request) []classRow {
	classes, err := state.Classes.List(r.Context())
	if err != nil {
		internalError(w, r, err)
		return nil
	}
	rows := make([]classRow, 0, len(classes))
	for _, class := range classes {
		definition, err := service.ParsedDefinition(class)
		if err != nil {
			internalError(w, r, err)
			return nil
		}
		rows = append(rows, classRow{ID: class.ID, Name: class.Name, FieldCount: len(definition.Fields)})
	}
	return rows
}

// classesList renders the class management page.
func classesList(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireUser(state, w, r); !ok {
			return
		}
		rows := classRows(state, w, r)
		if rows == nil {
			return
		}
		data := map[string]any{
			"CSRFToken":     csrfToken(w, state.Sessions, r),
			"Classes":       rows,
			"NewName":       "",
			"NewDefinition": "",
			"Error":         r.URL.Query().Get("error"),
		}
		renderTemplate(w, r, templates, "admin/classes.html", data, http.StatusOK)
	}
}

// classesCreate validates and stores a class from the form.
func classesCreate(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		if err := r.ParseForm(); err != nil {
			internalError(w, r, err)
			return
		}
		if !csrfOK(state, w, r) {
			return
		}
		name := r.PostFormValue("name")
		definition := json.RawMessage(r.PostFormValue("definition"))
		if _, err := state.Classes.Create(r.Context(), access, name, definition); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			data := map[string]any{
				"CSRFToken":     csrfToken(w, state.Sessions, r),
				"Classes":       classRows(state, w, r),
				"NewName":       name,
				"NewDefinition": r.PostFormValue("definition"),
				"Error":         message,
			}
			if data["Classes"] == nil {
				return
			}
			renderTemplate(w, r, templates, "admin/classes.html", data, http.StatusOK)
			return
		}
		redirect(w, r, "/admin/classes")
	}
}

// classForm shows the class editor.
func classForm(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireUser(state, w, r); !ok {
			return
		}
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		class, err := state.Classes.Get(r.Context(), id)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if class == nil {
			http.NotFound(w, r)
			return
		}
		definition, err := service.ParsedDefinition(*class)
		if err != nil {
			internalError(w, r, err)
			return
		}
		fields := make([]fieldRow, 0, len(definition.Fields))
		for _, field := range definition.Fields {
			fields = append(fields, fieldRow{
				Name:      field.Name,
				Type:      string(field.FieldType),
				Required:  field.Required,
				Localized: field.Localized,
				Options:   fmt.Sprint(field.Options),
			})
		}
		data := map[string]any{
			"CSRFToken":  csrfToken(w, state.Sessions, r),
			"Class":      map[string]any{"ID": class.ID, "Name": class.Name},
			"Definition": string(class.Definition),
			"Fields":     fields,
			"Error":      r.URL.Query().Get("error"),
		}
		renderTemplate(w, r, templates, "admin/class.html", data, http.StatusOK)
	}
}

// classUpdate stores an edited definition.
func classUpdate(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		if err := r.ParseForm(); err != nil {
			internalError(w, r, err)
			return
		}
		if !csrfOK(state, w, r) {
			return
		}
		if _, err := state.Classes.Update(r.Context(), access, id, json.RawMessage(r.PostFormValue("definition"))); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/classes/%d?error=%s", id, message))
			return
		}
		redirect(w, r, fmt.Sprintf("/admin/classes/%d", id))
	}
}

// classDelete removes an unused class.
func classDelete(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		if !csrfOK(state, w, r) {
			return
		}
		if err := state.Classes.Delete(r.Context(), access, id); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/classes?error=%s", message))
			return
		}
		redirect(w, r, "/admin/classes")
	}
}

var _ = strconv.Itoa // keep strconv available for the object handlers below
