package admin

// JSON API of the documents (ARCHITECTURE.md §5.3, §14, Phase 4).

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// createAutoRedirect records a system redirect for a moved or
// renamed published page (source type "auto"): the old URL keeps
// working. Failures only log — the move itself already succeeded.
func createAutoRedirect(ctx context.Context, state *service.AppState, before *core.Document, after *core.Document) {
	if state.Redirects == nil || before == nil || after == nil {
		return
	}
	if !before.Published || !after.Published ||
		before.Type != core.DocumentTypeDocument || after.Type != core.DocumentTypeDocument ||
		before.Path == "" || before.Path == after.Path || before.Path == "/" {
		return
	}
	// Rules work with addresses. Pages of a website that starts below the top
	// have another address than their path, and a page can change the website.
	from, source, reachable, err := state.Documents.AddressOf(ctx, before)
	if err != nil || !reachable || from == nil {
		return
	}
	to, target, reachable, err := state.Documents.AddressOf(ctx, after)
	if err != nil || !reachable || to == nil || source == "/" || from.ID == to.ID && source == target {
		return
	}
	// Replace any existing rule for the same source, and drop stale
	// rules pointing AT the new path (the page moved back — a rule
	// for its current path would shadow it): moving back and forth
	// must not grow redirect loops (/a -> /b -> /a).
	// Only rules the system created are replaced: administrator-managed
	// rules need settings.manage to change, so an editor's rename must
	// not delete them, and a manual rule for the old path wins.
	if rows, err := state.Redirects.List(ctx); err == nil {
		for index := range rows {
			if rows[index].SiteID == nil {
				continue
			}
			moved := *rows[index].SiteID == from.ID && rows[index].Source == source
			if !moved && (*rows[index].SiteID != to.ID || rows[index].Source != target) {
				continue
			}
			if rows[index].SourceType != "auto" {
				if moved {
					return
				}
				continue
			}
			_ = state.Redirects.Delete(ctx, rows[index].ID)
		}
	}
	input := store.RedirectInput{
		SiteID:     &from.ID,
		Source:     source,
		Target:     target,
		StatusCode: 301,
		SourceType: "auto",
		Priority:   1,
		Active:     true,
	}
	if from.ID != to.ID {
		input.TargetSiteID = &to.ID
	}
	if _, err := state.Redirects.Create(ctx, input); err != nil {
		slog.WarnContext(ctx, "auto redirect not created", "source", source, "target", target, "error", err)
	}
}

func documentMap(document core.Document) map[string]any {
	return map[string]any{
		"id":                      document.ID,
		"site_id":                 document.SiteID,
		"parent_id":               document.ParentID,
		"key":                     document.Key,
		"path":                    document.Path,
		"type":                    document.Type,
		"template":                document.Template,
		"controller":              document.Controller,
		"static_enabled":          document.StaticEnabled,
		"static_lifetime_minutes": document.StaticLifetimeMinutes,
		"static_generated_at":     staticGeneratedValue(document.StaticGeneratedAt),
		"language":                document.Language,
		"published":               document.Published,
		"locked":                  document.Locked,
		"seo_title":               document.SeoTitle,
		"seo_description":         document.SeoDescription,
		"seo_canonical":           document.SeoCanonical,
		"seo_robots":              document.SeoRobots,
		"nav_name":                document.NavName,
		"nav_title":               document.NavTitle,
		"nav_hidden":              document.NavHidden,
		"link_target":             document.LinkTarget,
		"link_document_id":        document.LinkDocumentID,
		"link_asset_id":           document.LinkAssetID,
		"email_subject":           document.EmailSubject,
		"email_from":              document.EmailFrom,
		"email_to":                document.EmailTo,
		"email_reply_to":          document.EmailReplyTo,
		"email_cc":                document.EmailCc,
		"email_bcc":               document.EmailBcc,
		"child_count":             document.ChildCount,
		"updated_at":              document.UpdatedAt,
	}
}

// apiDocumentGrid serves the studio document grid: all documents
// recursively, search (key/path/nav name) and type filter, ordered
// by path, paginated. Backs the global element selector search.
func apiDocumentGrid(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		perPage, _ := strconv.Atoi(query.Get("per_page"))
		grid, err := state.Documents.Grid(r.Context(), access,
			query.Get("q"), query.Get("type"), page, perPage)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(grid.Items))
		for _, document := range grid.Items {
			rows = append(rows, documentMap(document))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":    rows,
			"page":     grid.Page,
			"per_page": grid.PerPage,
			"total":    grid.Total,
			"pages":    grid.Pages,
		})
	}
}

func apiListDocuments(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var nodes []core.Document
		var err error
		if raw := r.URL.Query().Get("parent_id"); raw != "" {
			parentID, parseErr := parseIDString(raw)
			if parseErr != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent_id.", nil)
				return
			}
			if raw := r.URL.Query().Get("tag"); raw != "" {
				tagID, parseErr := parseIDString(raw)
				if parseErr != nil {
					respondError(w, r, core.ErrInvalid)
					return
				}
				nodes, err = state.Documents.ListTaggedChildren(r.Context(), access, parentID, tagID)
			} else {
				nodes, err = state.Documents.ListChildren(r.Context(), access, parentID)
			}
		} else {
			nodes, err = state.Documents.ListRoots(r.Context(), access)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(nodes))
		for _, node := range nodes {
			rows = append(rows, documentMap(node))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiListDocumentSites(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		sites, err := state.Documents.ListSites(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		defaultSite, err := state.Documents.DefaultSite(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(sites))
		for _, site := range sites {
			if !siteVisible(access, site.ID) {
				continue
			}
			// root_path lets the studio build public URLs (main domain +
			// path below the site root).
			rootPath := ""
			if site.RootDocumentID != nil {
				if path, err := state.Documents.DocumentPath(r.Context(), *site.RootDocumentID); err == nil {
					rootPath = path
				}
			}
			effectiveFrom := site.MailFrom
			if effectiveFrom == "" && state.Mails != nil {
				effectiveFrom = state.Mails.DefaultFrom()
			}
			rows = append(rows, map[string]any{
				"mail_from":                site.MailFrom,
				"effective_mail_from":      effectiveFrom,
				"mail_profiles":            state.Mails.Profiles(&site, &access),
				"mail_profile":             site.MailProfile,
				"root_path":                rootPath,
				"id":                       site.ID,
				"key":                      site.Key,
				"name":                     site.Name,
				"default_language":         site.DefaultLanguage,
				"root_document_id":         site.RootDocumentID,
				"is_default":               site.IsDefault,
				"is_effective_default":     defaultSite != nil && defaultSite.ID == site.ID,
				"domains":                  site.Domains,
				"error_document_id":        site.ErrorDocumentID,
				"redirect_to_main_domain":  site.RedirectToMainDomain,
				"redirect_unknown_domains": site.RedirectUnknownDomains,
				"error_documents":          site.ErrorDocuments,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func staticGeneratedValue(at *time.Time) any {
	if at == nil {
		return nil
	}
	return at.Format(time.RFC3339)
}

func apiCreateDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			SiteID     int64  `json:"site_id"`
			ParentID   *int64 `json:"parent_id"`
			Key        string `json:"key"`
			Type       string `json:"type"`
			Template   string `json:"template"`
			Controller string `json:"controller"`
			Language   string `json:"language"`
			SortIndex  int    `json:"sort_index"`
			SeoTitle   string `json:"seo_title"`
			NavName    string `json:"nav_name"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		// Pages always hang below an existing document (the site root
		// or deeper): parent-less creation would grow a second tree
		// root that no site covers. Site roots are designated from
		// existing pages (sites API), never created parent-less.
		if request.ParentID == nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "parent_id is required: documents are always created under a parent document.", nil)
			return
		}
		document, err := state.Documents.Create(r.Context(), access, userID, core.NewDocument{
			SiteID:     request.SiteID,
			ParentID:   request.ParentID,
			Key:        request.Key,
			Type:       request.Type,
			Template:   request.Template,
			Controller: request.Controller,
			Language:   request.Language,
			SortIndex:  request.SortIndex,
			SeoTitle:   request.SeoTitle,
			NavName:    request.NavName,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, documentMap(document))
	}
}

func documentBase(id int64) sqlc.GetLatestVersionNumberParams {
	return sqlc.GetLatestVersionNumberParams{ElementType: string(core.ElementDocument), ElementID: id}
}

// Serialize Studio writes across processes, including the interval between
// updating editables and recording the history entry. Never advance a stale
// client's base implicitly. Older clients may omit the precondition.
func guardDocumentWrite(state *service.AppState, w http.ResponseWriter, r *http.Request, access core.UserAccess, id int64, base *int64) (func(), bool) {
	ctx := r.Context()
	if base != nil {
		doc, err := state.Documents.Get(ctx, access, id)
		if err != nil {
			respondError(w, r, err)
			return nil, false
		}
		if doc == nil {
			writeAPIError(w, r, 404, "not_found", "Not found.", nil)
			return nil, false
		}
	}
	select {
	case state.DocumentWriteSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, false
	}
	var tx pgx.Tx
	var conn *pgx.Conn
	var err error
	if state.Pool.Stat().MaxConns() == 1 {
		// A pool with one connection cannot lend it to a long-lived lock.
		conn, err = pgx.ConnectConfig(ctx, state.Pool.Config().ConnConfig)
		if err == nil {
			tx, err = conn.Begin(ctx)
		}
	} else {
		tx, err = state.Pool.Begin(ctx)
	}
	release := func() {
		defer func() {
			if conn != nil {
				_ = conn.Close(context.Background())
			}
		}()
		if tx != nil {
			_ = tx.Rollback(context.Background())
		}
		<-state.DocumentWriteSlots
	}
	if err == nil {
		err = sqlc.New(tx).LockRelationTarget(ctx, core.RelationTargetLockKey("document-studio-write", id))
	}
	if err == nil && base != nil {
		var current int64
		current, err = sqlc.New(tx).GetLatestVersionNumber(ctx, documentBase(id))
		if err == nil && current != *base {
			release()
			writeAPIError(w, r, 409, "document_version_conflict", "A newer version exists. Copy your changes before reloading and compare them with the current version.", nil)
			return nil, false
		}
	}
	if err != nil {
		release()
		respondError(w, r, err)
		return nil, false
	}
	return release, true
}

func apiGetDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		base, err := sqlc.New(state.Pool).GetLatestVersionNumber(r.Context(), documentBase(id))
		if err != nil {
			respondError(w, r, err)
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document == nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		// ?editables=working: the saved draft the editor continues from;
		// e-mail documents always show it.
		load := state.Documents.Editables
		if r.URL.Query().Get("editables") == "working" || document.Type == core.DocumentTypeEmail {
			load = state.Documents.WorkingEditables
		}
		editables, err := load(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// The requesting user's autosave draft is their freshest state;
		// editor state and editmode preview must agree on it (rule 3).
		ownDraft, own, err := state.Documents.AutoSaveDraftEditables(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if ownDraft != nil && len(own) > 0 {
			editables = overlayDraftEditables(editables, own)
		}
		editableRows := make([]map[string]any, 0, len(editables))
		for _, editable := range editables {
			editableRows = append(editableRows, map[string]any{
				"name": editable.Name,
				"type": editable.Type,
				"data": json.RawMessage(editable.Data),
			})
		}
		payload := documentMap(*document)
		if ownDraft != nil && len(own) > 0 && ownDraft.BaseVersion != nil {
			base = int64(*ownDraft.BaseVersion)
		}
		payload["base_version"] = base
		payload["editables"] = editableRows
		writeJSON(w, http.StatusOK, payload)
	}
}

func apiBrickTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if user == nil {
			respondError(w, r, core.ErrNotFound)
			return
		}
		translations, err := state.Settings.TranslationsByLanguage(r.Context(), user.Language)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, service.LocalizeBricks(state.Bricks.Types(), translations, user.Language))
	}
}

// apiEditableTypes lists the registered editable types (the core set
// plus data/editables extensions).
func apiEditableTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, state.Editables.Types())
	}
}

// apiReloadExtensions rescans the extension folders on disk (settings.
// manage): new brick/editable folders and templates are picked up
// without restart.
func apiReloadExtensions(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to reload extensions.", nil)
			return
		}
		if err := state.Bricks.Reload(state.Config.BricksDir); err != nil {
			respondError(w, r, err)
			return
		}
		if err := state.Editables.Reload(state.Config.EditablesDir); err != nil {
			respondError(w, r, err)
			return
		}
		themes.Reload()
		templates, err := themes.Default()
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"bricks":    len(state.Bricks.Types()),
			"editables": len(state.Editables.Types()),
			"templates": len(templates.DocumentTemplates()) + len(templates.EmailTemplates()),
		})
	}
}

func apiDocumentAreas(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		template := r.URL.Query().Get("template")
		if template == "" {
			template = "site/documents/default.html"
		}
		areas := service.TemplateAreas(template)
		if !service.TemplateAreasRegistered(template) {
			// Project templates, including the default, define their own areas.
			dirs := []string{}
			if raw := r.URL.Query().Get("site_id"); raw != "" {
				if siteID, err := strconv.ParseInt(raw, 10, 64); err == nil && siteID > 0 {
					if key, kerr := state.Documents.SiteKey(r.Context(), siteID); kerr == nil && key != "" {
						dirs = append(dirs, filepath.Join(state.Config.ThemesDir, "sites", key))
					}
				}
			}
			dirs = append(dirs, state.Config.ThemesDir)
			if parsed := service.TemplateAreasFromDirs(dirs, template); len(parsed) > 0 {
				areas = parsed
			} else if parsed := service.TemplateAreasFromFS(state.BundleTemplates, template); len(parsed) > 0 {
				areas = parsed
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"template": template,
			"areas":    areas,
		})
	}
}

func apiSaveDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion *int64 `json:"base_version"`
			Editables   []struct {
				Name string          `json:"name"`
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"editables"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		editables := make([]core.DocumentEditable, 0, len(request.Editables))
		for _, editable := range request.Editables {
			editables = append(editables, core.DocumentEditable{
				Name: editable.Name,
				Type: editable.Type,
				Data: editable.Data,
			})
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, request.BaseVersion)
		if !ok {
			return
		}
		defer release()
		version, err := state.Documents.SaveEditables(r.Context(), access, userID, id, editables)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoThumbnails(r.Context(), state, userID, core.EditableAssetIDs(editables)...)
		followThumbnails(r.Context(), state, core.EditableAssetIDs(editables)...)
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

// apiPutDocumentDraft stores the calling user's autosave draft
// (rule 3, §5.7): no version, private per document and user.
func apiPutDocumentDraft(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion *int64 `json:"base_version"`
			Editables   []struct {
				Name string          `json:"name"`
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"editables"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		editables := make([]core.DocumentEditable, 0, len(request.Editables))
		for _, editable := range request.Editables {
			editables = append(editables, core.DocumentEditable{
				Name: editable.Name,
				Type: editable.Type,
				Data: editable.Data,
			})
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, request.BaseVersion)
		if !ok {
			return
		}
		defer release()
		draft, err := state.Documents.SaveAutoSaveDraft(r.Context(), access, userID, id, editables)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, draftResponse(draft))
	}
}

// apiGetDocumentDraft returns the calling user's autosave draft or 204
// when none exists ("Entwurf fortsetzen oder verwerfen"); 204 keeps the
// browser console free of failed requests for the normal "no draft" case.
func apiGetDocumentDraft(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		draft, rows, err := state.Documents.AutoSaveDraftEditables(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if draft == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// "differs" tells the editor whether the draft holds work that
		// the plain working chain does not (resume offer).
		working, err := state.Documents.Editables(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		editableRows := make([]map[string]any, 0, len(rows))
		for _, editable := range rows {
			editableRows = append(editableRows, map[string]any{
				"name": editable.Name,
				"type": editable.Type,
				"data": json.RawMessage(editable.Data),
			})
		}
		payload := draftResponse(draft)
		payload["editables"] = editableRows
		payload["differs"] = draftDiffers(working, rows)
		writeJSON(w, http.StatusOK, payload)
	}
}

// apiDeleteDocumentDraft discards the calling user's autosave draft.
func apiDeleteDocumentDraft(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		existed, err := state.Documents.DiscardAutoSaveDraft(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if !existed {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "No draft available.", nil)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func draftResponse(draft *versioning.Draft) map[string]any {
	payload := map[string]any{
		"updated_at": draft.UpdatedAt,
	}
	if draft.BaseVersion != nil {
		payload["base_version"] = *draft.BaseVersion
	}
	return payload
}

// canonicalEditableMap builds name → canonical JSON so draft rows and
// working-chain rows compare without encoding order noise.
func canonicalEditableMap(rows []core.DocumentEditable) map[string]string {
	result := make(map[string]string, len(rows))
	for _, row := range rows {
		var decoded any
		if err := json.Unmarshal(row.Data, &decoded); err != nil {
			result[row.Name] = string(row.Data)
			continue
		}
		encoded, err := json.Marshal(decoded)
		if err != nil {
			result[row.Name] = string(row.Data)
			continue
		}
		result[row.Name] = string(encoded)
	}
	return result
}

// draftDiffers reports whether the draft holds values other than the
// working chain (the editor shows the resume offer only then).
func draftDiffers(working []core.DocumentEditable, draft []core.DocumentEditable) bool {
	plain := canonicalEditableMap(working)
	stored := canonicalEditableMap(draft)
	if len(plain) != len(stored) {
		return true
	}
	for name, value := range stored {
		if plain[name] != value {
			return true
		}
	}
	return false
}

// apiConvertDocument changes the document type (can_save).
func apiConvertDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Type string `json:"type"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		document, err := state.Documents.Convert(r.Context(), access, userID, id, request.Type)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, documentMap(document))
	}
}

// apiDocumentTranslations lists the translation group members.
func apiDocumentTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		documents, err := state.Documents.Translations(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(documents))
		for _, document := range documents {
			rows = append(rows, documentMap(document))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiCreateDocumentTranslation creates a linked translation under
// the target-language folder (POST body: {language, inherit}).
func apiCreateDocumentTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Language string `json:"language"`
			Inherit  bool   `json:"inherit"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		created, err := state.Documents.CreateTranslation(r.Context(), access, userID, id, request.Language, request.Inherit)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, documentMap(created))
	}
}

// apiLinkDocumentTranslation links (POST) or unlinks (DELETE) a
// translation.
func apiLinkDocumentTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		targetID, err := strconv.ParseInt(chi.URLParam(r, "targetId"), 10, 64)
		if err != nil || targetID < 1 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "targetId must be a positive number.", nil)
			return
		}
		if r.Method == http.MethodPost {
			if err := state.Documents.LinkTranslation(r.Context(), access, id, targetID); err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		if err := state.Documents.DetachTranslation(r.Context(), access, id, targetID); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiDocumentVersions lists the version history of a document (can_view).
func apiDocumentVersions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		versions, err := state.Documents.History(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(versions))
		for _, version := range versions {
			rows = append(rows, map[string]any{
				"number":        version.Number,
				"kind":          version.Kind,
				"note":          version.Note,
				"restored_from": version.RestoredFrom,
				"content_hash":  version.ContentHash,
				"created_at":    version.CreatedAt,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiRestoreDocumentVersion loads an old version into the working draft
// (can_save): body {version: number}.
// apiVersionNumber parses the {version} path parameter; garbage
// answers 404 like apiID.
func apiVersionNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	number, ok := apiVersionNumberValue(r)
	if !ok {
		writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
		return 0, false
	}
	return number, true
}

// apiVersionNumberValue parses the {version} path parameter without
// writing a response.
func apiVersionNumberValue(r *http.Request) (int, bool) {
	number, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || number < 1 {
		return 0, false
	}
	return number, true
}

// apiDeleteVersion removes one version from the history of an element
// (save right, checked by the service).
func apiDeleteVersion(state *service.AppState, remove func(ctx context.Context, access core.UserAccess, userID, id int64, number int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, ok := apiVersionNumber(w, r)
		if !ok {
			return
		}
		if err := remove(r.Context(), access, userID, id, number); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiPublishDocumentVersion publishes one old version directly
// (can_publish): the snapshot becomes live in one step.
func apiPublishDocumentVersion(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, ok := apiVersionNumber(w, r)
		if !ok {
			return
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, nil)
		if !ok {
			return
		}
		defer release()
		version, err := state.Documents.PublishVersion(r.Context(), access, userID, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiRestoreDocumentVersion(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion *int64 `json:"base_version"`
			Version     int    `json:"version"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if request.Version < 1 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "version must be a positive number.", nil)
			return
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, request.BaseVersion)
		if !ok {
			return
		}
		defer release()
		version, err := state.Documents.RestoreVersion(r.Context(), access, userID, id, request.Version)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiUpdateDocumentSettings(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion           *int64 `json:"base_version"`
			Template              string `json:"template"`
			Controller            string `json:"controller"`
			StaticEnabled         bool   `json:"static_enabled"`
			StaticLifetimeMinutes int    `json:"static_lifetime_minutes"`
			Language              string `json:"language"`
			SeoTitle              string `json:"seo_title"`
			SeoDescription        string `json:"seo_description"`
			SeoCanonical          string `json:"seo_canonical"`
			SeoRobots             string `json:"seo_robots"`
			NavName               string `json:"nav_name"`
			NavTitle              string `json:"nav_title"`
			NavHidden             bool   `json:"nav_hidden"`
			LinkTarget            string `json:"link_target"`
			LinkDocumentID        *int64 `json:"link_document_id"`
			LinkAssetID           *int64 `json:"link_asset_id"`
			EmailSubject          string `json:"email_subject"`
			EmailFrom             string `json:"email_from"`
			EmailTo               string `json:"email_to"`
			EmailReplyTo          string `json:"email_reply_to"`
			EmailCc               string `json:"email_cc"`
			EmailBcc              string `json:"email_bcc"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, request.BaseVersion)
		if !ok {
			return
		}
		defer release()
		if state.EditLocks != nil {
			lock, err := state.EditLocks.Get(r.Context(), access, userID, "document", id)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if lock.Locked && !lock.Mine {
				writeAPIError(w, r, 409, "conflict", "The element is currently being edited by another user.", nil)
				return
			}
		}
		document, err := state.Documents.UpdateSettings(r.Context(), access, id, core.Document{
			Template:              request.Template,
			Controller:            request.Controller,
			StaticEnabled:         request.StaticEnabled,
			StaticLifetimeMinutes: request.StaticLifetimeMinutes,
			Language:              request.Language,
			SeoTitle:              request.SeoTitle,
			SeoDescription:        request.SeoDescription,
			SeoCanonical:          request.SeoCanonical,
			SeoRobots:             request.SeoRobots,
			NavName:               request.NavName,
			NavTitle:              request.NavTitle,
			NavHidden:             request.NavHidden,
			LinkTarget:            request.LinkTarget,
			LinkDocumentID:        request.LinkDocumentID,
			LinkAssetID:           request.LinkAssetID,
			EmailSubject:          request.EmailSubject,
			EmailFrom:             request.EmailFrom,
			EmailTo:               request.EmailTo,
			EmailReplyTo:          request.EmailReplyTo,
			EmailCc:               request.EmailCc,
			EmailBcc:              request.EmailBcc,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, documentMap(document))
	}
}

// apiUnpublishDocument withdraws the publication of a document.
func apiUnpublishDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, nil)
		if !ok {
			return
		}
		defer release()
		version, err := state.Documents.Unpublish(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followReferences(r.Context(), state, id, false)
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiPublishDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion *int64 `json:"base_version"`
			Editables   []struct {
				Name string          `json:"name"`
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"editables"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		editables := make([]core.DocumentEditable, 0, len(request.Editables))
		for _, editable := range request.Editables {
			editables = append(editables, core.DocumentEditable{
				Name: editable.Name,
				Type: editable.Type,
				Data: editable.Data,
			})
		}
		release, ok := guardDocumentWrite(state, w, r, access, id, request.BaseVersion)
		if !ok {
			return
		}
		defer release()
		version, err := state.Documents.Publish(r.Context(), access, userID, id, editables)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoThumbnails(r.Context(), state, userID, core.EditableAssetIDs(editables)...)
		followThumbnails(r.Context(), state, core.EditableAssetIDs(editables)...)
		followReferences(r.Context(), state, id, false)
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiRenameDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Key string `json:"key"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		before, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		document, err := state.Documents.Rename(r.Context(), access, id, request.Key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		createAutoRedirect(r.Context(), state, before, &document)
		followReferences(r.Context(), state, id, true)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   document.ID,
			"key":  document.Key,
			"path": document.Path,
		})
	}
}

func apiLockDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Locked  bool `json:"locked"`
			Subtree bool `json:"subtree,omitempty"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if request.Subtree {
			count, err := state.Documents.SetLockedSubtree(r.Context(), access, id, request.Locked)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"locked": request.Locked, "subtree": true, "count": count})
			return
		}
		document, err := state.Documents.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     document.ID,
			"locked": document.Locked,
		})
	}
}

func apiDeleteDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document == nil {
			respondError(w, r, core.ErrNotFound)
			return
		}
		deleteWithDependencies(state, w, r, core.ElementKindDocument, id, document.Path, access, func() error {
			return state.Documents.Delete(r.Context(), access, id)
		})
	}
}
