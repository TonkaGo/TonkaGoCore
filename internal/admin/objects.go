package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
)

// objectRow is the template view of one tree node.
type objectRow struct {
	ID        int64
	Path      string
	Type      string
	ClassName string
	Published bool
}

// flattenTree walks the tree depth first for the list view. Class names
// resolve through the class service; folders show "–".
func flattenTree(state *service.AppState, access core.UserAccess, w http.ResponseWriter, r *http.Request, parents []core.Object) []objectRow {
	rows := make([]objectRow, 0, len(parents))
	for _, node := range parents {
		className := "–"
		if node.ClassID != nil {
			class, err := state.Classes.Get(r.Context(), *node.ClassID)
			if err != nil {
				internalError(w, r, err)
				return nil
			}
			if class != nil {
				className = class.Name
			}
		}
		rows = append(rows, objectRow{
			ID:        node.ID,
			Path:      node.Path,
			Type:      node.Type,
			ClassName: className,
			Published: node.Published,
		})
		children, err := state.Objects.ListChildren(r.Context(), access, node.ID)
		if err != nil {
			// A missing list right for a subtree is not fatal for the
			// page; other branches still render.
			if err == core.ErrForbidden {
				continue
			}
			internalError(w, r, err)
			return nil
		}
		rows = append(rows, flattenTree(state, access, w, r, children)...)
		if rows == nil {
			return nil
		}
	}
	return rows
}

// collectFolders returns all folder nodes for the parent selector. It
// returns nil only on internal errors; an empty tree yields an empty
// slice.
func collectFolders(state *service.AppState, access core.UserAccess, w http.ResponseWriter, r *http.Request, nodes []core.Object) []core.Object {
	folders := make([]core.Object, 0)
	for _, node := range nodes {
		if node.Type == core.ObjectTypeFolder {
			folders = append(folders, node)
		}
		children, err := state.Objects.ListChildren(r.Context(), access, node.ID)
		if err != nil {
			if err == core.ErrForbidden {
				continue
			}
			internalError(w, r, err)
			return nil
		}
		folders = append(folders, collectFolders(state, access, w, r, children)...)
		if folders == nil {
			return nil
		}
	}
	return folders
}

// objectsList renders the tree page with the create form.
func objectsList(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		roots, err := state.Objects.ListRoots(r.Context(), access)
		if err != nil {
			internalError(w, r, err)
			return
		}
		nodes := flattenTree(state, access, w, r, roots)
		if nodes == nil {
			return
		}
		folders := collectFolders(state, access, w, r, roots)
		if folders == nil {
			return
		}
		folderOptions := make([]objectRow, 0, len(folders))
		for _, folder := range folders {
			folderOptions = append(folderOptions, objectRow{ID: folder.ID, Path: folder.Path})
		}

		classes, err := state.Classes.List(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		classNames := make([]string, 0, len(classes))
		for _, class := range classes {
			classNames = append(classNames, class.Name)
		}

		data := map[string]any{
			"CSRFToken":  csrfToken(w, state.Sessions, r),
			"Nodes":      nodes,
			"Folders":    folderOptions,
			"ClassNames": classNames,
			"Error":      r.URL.Query().Get("error"),
		}
		renderTemplate(w, r, templates, "admin/objects.html", data, http.StatusOK)
	}
}

// objectsCreate stores a new folder or object from the form.
func objectsCreate(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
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

		var parentID *int64
		if raw := r.PostFormValue("parent_id"); raw != "" {
			parsed, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			parentID = &parsed
		}
		key := r.PostFormValue("key")

		var err error
		if r.PostFormValue("kind") == "folder" {
			_, err = state.Objects.CreateFolder(r.Context(), access, sessionUserIDValue(state, r), parentID, key, 0)
		} else {
			data, dataErr := decodeFormData(r.PostFormValue("data"))
			if dataErr != nil {
				redirect(w, r, "/admin/objects?error=Ung%%C3%%BCltiges+JSON+in+den+Daten.")
				return
			}
			_, err = state.Objects.CreateObject(r.Context(), access, sessionUserIDValue(state, r), parentID, key, r.PostFormValue("class"), data, 0)
		}
		if err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects?error=%s", message))
			return
		}
		redirect(w, r, "/admin/objects")
	}
}

// objectForm renders the object detail page with the data form and the
// version history.
func objectForm(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		object, err := state.Objects.Get(r.Context(), access, id)
		if err != nil {
			if message := uiMessage(w, r, err); message == "" {
				return
			}
			http.NotFound(w, r)
			return
		}
		if object == nil {
			http.NotFound(w, r)
			return
		}

		data := map[string]any{
			"CSRFToken": csrfToken(w, state.Sessions, r),
			"Object":    object,
			"IsFolder":  object.Type == core.ObjectTypeFolder,
			"Error":     r.URL.Query().Get("error"),
			"Notice":    r.URL.Query().Get("notice"),
		}
		if !data["IsFolder"].(bool) {
			className := ""
			if object.ClassID != nil {
				class, err := state.Classes.Get(r.Context(), *object.ClassID)
				if err != nil {
					internalError(w, r, err)
					return
				}
				if class != nil {
					className = class.Name
				}
			}
			history, err := state.Objects.History(r.Context(), access, id)
			if err != nil {
				internalError(w, r, err)
				return
			}
			data["ClassName"] = className
			data["Data"] = string(object.Data)
			data["Versions"] = history
			base := 0
			if len(history) > 0 {
				base = history[0].Number
			}
			data["BaseVersion"] = base
		}
		renderTemplate(w, r, templates, "admin/object.html", data, http.StatusOK)
	}
}

// objectSave records a working-state change from the data form.
func objectSave(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, baseVersion, ok := objectActionParams(state, w, r)
		if !ok {
			return
		}
		data, err := decodeFormData(r.PostFormValue("data"))
		if err != nil {
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, "Ungültiges JSON in den Daten."))
			return
		}
		if _, err := state.Objects.Save(r.Context(), access, sessionUserIDValue(state, r), id, data, baseVersion, nil); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, message))
			return
		}
		redirect(w, r, fmt.Sprintf("/admin/objects/%d?notice=Gespeichert.", id))
	}
}

// objectPublish publishes the newest version.
func objectPublish(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, baseVersion, ok := objectActionParams(state, w, r)
		if !ok {
			return
		}
		if _, err := state.Objects.Publish(r.Context(), access, sessionUserIDValue(state, r), id, baseVersion); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, message))
			return
		}
		redirect(w, r, fmt.Sprintf("/admin/objects/%d?notice=Ver%%C3%%B6ffentlicht.", id))
	}
}

// objectUnpublish takes the object offline.
func objectUnpublish(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := requireUser(state, w, r)
		if !ok {
			return
		}
		id, baseVersion, ok := objectActionParams(state, w, r)
		if !ok {
			return
		}
		if _, err := state.Objects.Unpublish(r.Context(), access, sessionUserIDValue(state, r), id, baseVersion); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, message))
			return
		}
		redirect(w, r, fmt.Sprintf("/admin/objects/%d?notice=Zur%%C3%%BCckgezogen.", id))
	}
}

// objectRestore loads an old version into the working state.
func objectRestore(state *service.AppState) http.HandlerFunc {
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
		number, err := strconv.Atoi(r.PostFormValue("number"))
		if err != nil || number < 1 {
			http.NotFound(w, r)
			return
		}
		if _, err := state.Objects.Restore(r.Context(), access, sessionUserIDValue(state, r), id, number); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, message))
			return
		}
		redirect(w, r, fmt.Sprintf("/admin/objects/%d?notice=Version+%d+wiederhergestellt.", id, number))
	}
}

// objectDelete removes the object with its versions.
func objectDelete(state *service.AppState) http.HandlerFunc {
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
		if err := state.Objects.Delete(r.Context(), access, id); err != nil {
			message := uiMessage(w, r, err)
			if message == "" {
				return
			}
			redirect(w, r, fmt.Sprintf("/admin/objects?error=%s", message))
			return
		}
		redirect(w, r, "/admin/objects?notice=Gel%%C3%%B6scht.")
	}
}

// objectActionParams parses the id and base_version of a POST action and
// validates the CSRF token.
func objectActionParams(state *service.AppState, w http.ResponseWriter, r *http.Request) (int64, int, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return 0, 0, false
	}
	if err := r.ParseForm(); err != nil {
		internalError(w, r, err)
		return 0, 0, false
	}
	if !csrfOK(state, w, r) {
		return 0, 0, false
	}
	baseVersion := 0
	if raw := r.PostFormValue("base_version"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			redirect(w, r, fmt.Sprintf("/admin/objects/%d?error=%s", id, "Ungültige Basis-Version."))
			return 0, 0, false
		}
		baseVersion = parsed
	}
	return id, baseVersion, true
}

// decodeFormData parses the data textarea (JSON with UseNumber semantics).
func decodeFormData(raw string) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var data map[string]any
	if err := decoder.Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}

// sessionUserIDValue reads the logged in user id for service calls.
func sessionUserIDValue(state *service.AppState, r *http.Request) int64 {
	return state.Sessions.GetInt64(r.Context(), sessionUserID)
}
