package admin

// Preview endpoint: renders a document with its live editables into the
// page template so the studio can show the layout (ARCHITECTURE.md
// §5.7 rule 8 — read-only, noindex, session + can_view). The editmode
// view places markers the studio editor attaches inputs to.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/internal/formview"
	siteform "github.com/TonkaGo/TonkaGoCore/site/form"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func apiDocumentPreview(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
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
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		// Editors see the working draft on top of the live state.
		editables, err := state.Documents.WorkingEditables(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// The user's own autosave draft wins over the shared working
		// draft (rule 3, §5.7).
		ownDraft, own, err := state.Documents.AutoSaveDraftEditables(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if ownDraft != nil && len(own) > 0 {
			editables = overlayDraftEditables(editables, own)
		}

		// mode=view is the read-only preview window: the public look, no
		// editor markers and no empty drop placeholders. The layout editor
		// iframe asks for the editmode preview (default).
		html, err := renderDocumentPreview(r.Context(), state, themes, documentPreview{
			Access: access, Document: document, Editables: editables, Published: document.Published,
			Editmode: r.URL.Query().Get("mode") != "view", AssetURL: previewAssetURL,
		})
		if err != nil {
			respondPreviewError(w, r, err)
			return
		}
		writePreviewHTML(w, html)
	}
}

func writePreviewHTML(w http.ResponseWriter, html string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	// Draft content must not land in shared caches.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

// documentPreview is one rendering of a page or email outside the public
// site.
type documentPreview struct {
	Access    core.UserAccess
	Document  *core.Document
	Editables []core.DocumentEditable
	Published bool
	Editmode  bool
	AssetURL  render.AssetURL
	// Shared is set for a time-limited link: its visitor sees neither unsaved
	// drafts nor other unpublished documents.
	Shared bool
}

// previewScope says whose rights a preview uses and who reads it.
type previewScope struct {
	core.UserAccess
	shared   bool
	document int64
}

func (s previewScope) bindTrees(ctx context.Context, state *service.AppState, view *render.DocumentView, siteID int64) {
	if s.shared {
		service.BindSharedTrees(ctx, state, view, siteID, s.document, s.UserAccess)
		return
	}
	service.BindTrees(ctx, state, view, siteID, &s.UserAccess)
}

// one hides another unpublished document for a time-limited link.
func (s previewScope) one(document *core.Document, err error) (*core.Document, error) {
	if err != nil || document == nil || s.shared && !document.Published && document.ID != s.document {
		return nil, err
	}
	return document, nil
}

// visible leaves out other unpublished documents for a time-limited link.
func (s previewScope) visible(documents []core.Document, err error) ([]core.Document, error) {
	if err != nil || !s.shared {
		return documents, err
	}
	return slices.DeleteFunc(slices.Clone(documents), func(d core.Document) bool { return !d.Published && d.ID != s.document }), nil
}

// renderDocumentPreview renders a page or email with the given content and
// the rights of the access.
func renderDocumentPreview(ctx context.Context, state *service.AppState, themes *render.ThemeResolver, preview documentPreview) (string, error) {
	document := preview.Document
	website, siteKey, err := previewSite(ctx, state, document)
	if err != nil {
		return "", err
	}
	templates, err := previewEngine(themes, siteKey)
	if err != nil {
		return "", err
	}
	navigation, err := state.Documents.NavigationForSite(ctx, document, website)
	if err != nil {
		return "", err
	}
	templateName := document.Template
	if templateName == "" {
		templateName = "site/documents/default.html"
	}
	layoutName := "site/layout.html"
	viewName := templateName
	if resolution := state.DocumentControllers.ResolveFor(siteKey, templateName, document.Controller); resolution.View != "" || resolution.Layout != "" {
		if resolution.View != "" {
			viewName = resolution.View
		}
		if resolution.Layout != "" {
			layoutName = resolution.Layout
		}
	}
	view := previewDocumentView(ctx, state, templates, website, previewScope{UserAccess: preview.Access, shared: preview.Shared, document: document.ID}, document.Language, preview.Editables, document, preview.Editmode, preview.AssetURL)
	data := map[string]any{
		"Document": map[string]any{
			"ID":        document.ID,
			"Path":      document.Path,
			"Title":     document.SeoTitle,
			"NavName":   document.NavName,
			"Language":  document.Language,
			"Published": preview.Published,
		},
		// editor-style placements: {{ .Doc.Editable.Input "headline" }},
		// {{ .Doc.Editable.Area "content" }} with editmode markers.
		"Doc": view,
		// Nested navigation so the preview shows the real page
		// chrome (Unter-Seiten included).
		"Navigation": navigation,
		"Subject":    document.EmailSubject,
		"Data":       map[string]any{},
		"Form":       previewForm(languageSupportForPreview(ctx, state, document.Language)),
		"SiteName":   state.Settings.ValueOf(ctx, "site_name"),
		"Year":       time.Now().Format("2006"),
	}
	if document.Type == core.DocumentTypeDocument || document.Type == core.DocumentTypeEmail {
		controllerEditables, controllerBricks := service.ControllerEditableData(preview.Editables)
		content := service.NewPageContent(state.Objects, state.Assets, state.Documents, state.Dependencies, document.Language).ReadOnly()
		request := site.DocumentRequest{
			Tree:       view.Tree,
			Translate:  view.Translation().Translate,
			DocumentID: document.ID, Path: document.Path, Language: document.Language, SiteKey: siteKey, Preview: true,
			Objects: content.Objects, Assets: content.Assets, Documents: content.Documents,
			Editables: controllerEditables, Bricks: controllerBricks, AssetLink: preview.AssetURL,
		}
		if document.Type == core.DocumentTypeDocument {
			request.Response = site.NewResponse()
		}
		controllerData, err := state.DocumentControllers.ExecuteResolved(ctx, siteKey, templateName, document.Controller, request)
		if err != nil {
			return "", err
		}
		data["Controller"] = controllerData
		if form, ok := data["Form"].(*formview.View); ok && request.Response != nil {
			form.Attach(request.Response.Forms())
		}
	}
	if document.Type == core.DocumentTypeEmail && strings.HasPrefix(templateName, "site/emails/") {
		return templates.RenderEmail(templateName, data)
	}
	return templates.RenderLayout(templates.LayoutFor(layoutName, viewName), viewName, data)
}

// writePreviewError renders a standalone HTML error page for the
// version preview iframe. The iframe only ever receives HTML — never
// the JSON error envelope of the API.
func writePreviewError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, render.ErrTemplateMissing) {
		writePreviewErrorPage(w, r, http.StatusNotFound, "The template of this page was not found. Check the template in the document settings (document configuration).")
		return
	}
	if errors.Is(err, site.ErrReadOnly) {
		writePreviewErrorPage(w, r, http.StatusConflict, "The controller of this page changes content. This is not possible in a preview. The controller should check c.Preview first.")
		return
	}
	status, _, message, _ := mapServiceError(err)
	if status == http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "admin request failed", "error", err)
		message = "The preview of this version could not be loaded."
	}
	writePreviewErrorPage(w, r, status, message)
}

// writePreviewPlainError is writePreviewError for the guards that
// currently answer with the JSON envelope (session, id, version).
func writePreviewPlainError(w http.ResponseWriter, r *http.Request, status int, message string) {
	writePreviewErrorPage(w, r, status, message)
}

func writePreviewErrorPage(w http.ResponseWriter, r *http.Request, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!doctype html><html lang=\"%s\"><head><meta charset=\"utf-8\"/><title>%s</title></head><body><p role=\"alert\">%s</p></body></html>",
		messages.Match(messageLanguage(r)), html.EscapeString(localize(r, "Preview")), html.EscapeString(localize(r, message)))
}

// respondPreviewError maps a domain error onto the HTML error page.
func respondPreviewError(w http.ResponseWriter, r *http.Request, err error) {
	writePreviewError(w, r, err)
}

// apiDocumentVersionPreview renders one snapshot version read-only
// (can_view), like the editor preview but with the version's
// sanitized editables and live=false. A missing or malformed
// snapshot answers with an HTML error page instead of falling back
// to the current document state (the editor version preview must
// never silently show the wrong content).
func apiDocumentVersionPreview(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiPreviewUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiPreviewID(w, r)
		if !ok {
			return
		}
		number, ok := apiPreviewVersionNumber(w, r)
		if !ok {
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondPreviewError(w, r, err)
			return
		}
		if document == nil {
			writePreviewPlainError(w, r, http.StatusNotFound, "Not found.")
			return
		}
		_, editables, err := state.Documents.VersionEditables(r.Context(), access, id, number)
		if err != nil {
			respondPreviewError(w, r, err)
			return
		}
		html, err := renderDocumentPreview(r.Context(), state, themes, documentPreview{
			Access: access, Document: document, Editables: editables, AssetURL: previewAssetURL,
		})
		if err != nil {
			respondPreviewError(w, r, err)
			return
		}
		writePreviewHTML(w, html)
	}
}

// apiPreviewUser mirrors apiUser for the version preview iframe:
// the session check answers with the HTML error page, never JSON.
func apiPreviewUser(state *service.AppState, w http.ResponseWriter, r *http.Request) (int64, core.UserAccess, bool) {
	if !state.Sessions.Exists(r.Context(), sessionUserID) {
		writePreviewPlainError(w, r, http.StatusUnauthorized, "Not signed in.")
		return 0, core.UserAccess{}, false
	}
	userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
	access, err := state.Auth.Access(r.Context(), userID)
	if err != nil {
		writePreviewPlainError(w, r, http.StatusUnauthorized, "Not signed in.")
		return 0, core.UserAccess{}, false
	}
	if stamp := state.Sessions.GetString(r.Context(), sessionPasswordStamp); stamp != "" {
		current, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
		if hashErr != nil || current != stamp {
			_ = state.Sessions.Destroy(r.Context())
			writePreviewPlainError(w, r, http.StatusUnauthorized, "Not signed in.")
			return 0, core.UserAccess{}, false
		}
	}
	return userID, access, true
}

// apiPreviewID / apiPreviewVersionNumber mirror apiID /
// apiVersionNumber for the version preview iframe: invalid values get
// the HTML error page, never the JSON envelope.
func apiPreviewID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := apiIDValue(r)
	if !ok {
		writePreviewPlainError(w, r, http.StatusNotFound, "Not found.")
		return 0, false
	}
	return id, true
}

func apiPreviewVersionNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	number, ok := apiVersionNumberValue(r)
	if !ok {
		writePreviewPlainError(w, r, http.StatusNotFound, "Not found.")
		return 0, false
	}
	return number, true
}

// snippetResolverFor renders snippet/renderlet targets (documents
// through their templates, objects through objects/<class>.html)
// for the preview and version-preview views.
func snippetResolverFor(state *service.AppState, templates *render.TemplateEngine, scope previewScope, languages render.LanguageSupport, assetURL render.AssetURL) render.SnippetResolver {
	if templates == nil {
		return func(context.Context, string, int64) (string, bool, error) {
			return "", false, nil
		}
	}
	access := scope.UserAccess
	depth := 0
	// Depth, total budget and render stack, as on public pages.
	total := 0
	const maxSnippetRenders = 100
	active := map[string]bool{}
	var resolver render.SnippetResolver
	resolver = func(ctx context.Context, kind string, id int64) (string, bool, error) {
		key := kind + ":" + strconv.FormatInt(id, 10)
		if depth >= 5 || total >= maxSnippetRenders || active[key] {
			return "", false, nil
		}
		depth++
		total++
		active[key] = true
		defer func() { depth--; delete(active, key) }()
		if kind == "object" {
			summary, err := previewObjects(state, access).ObjectForTemplate(ctx, &id, "")
			if err != nil {
				return "", false, err
			}
			if summary == nil {
				return "", false, nil
			}
			entryData := map[string]any{}
			_ = json.Unmarshal(summary.Data, &entryData)
			subView := render.NewDocumentView(ctx, nil, state.Bricks, state.Editables, assetURL, false, previewObjects(state, access))
			subView.SetSourcedSelectResolver(state.Objects.ResolveSourcedSelects)
			wirePreviewLookups(subView, state, scope)
			subView.SetSnippetResolver(resolver)
			html, err := templates.Render("objects/"+summary.ClassKey+".html", map[string]any{"Object": entryData, "Data": entryData, "Doc": subView})
			if errors.Is(err, render.ErrTemplateMissing) {
				return "", false, nil
			}
			if err != nil {
				return "", false, err
			}
			return html, true, nil
		}
		document, err := state.Documents.Get(ctx, access, id)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) {
				return "", false, nil
			}
			return "", false, err
		}
		if document == nil {
			return "", false, nil
		}
		editables, err := state.Documents.WorkingEditables(ctx, access, id)
		if err != nil {
			return "", false, err
		}
		if !scope.shared {
			if ownDraft, own, err := state.Documents.AutoSaveDraftEditables(ctx, access, access.UserID, id); err == nil && ownDraft != nil && len(own) > 0 {
				editables = overlayDraftEditables(editables, own)
			}
		}
		website, siteKey, err := previewSite(ctx, state, document)
		if err != nil {
			return "", false, err
		}
		navigation, err := state.Documents.NavigationForSite(ctx, document, website)
		if err != nil {
			return "", false, err
		}
		subView := render.NewDocumentView(ctx, editables, state.Bricks, state.Editables, assetURL, false, previewObjects(state, access))
		scope.bindTrees(ctx, state, subView, siteIDOf(website))
		subView.SetSourcedSelectResolver(state.Objects.ResolveSourcedSelects)
		wirePreviewLookups(subView, state, scope)
		subView.SetSnippetResolver(resolver)
		support := languages
		if document.Language != languages.Language {
			support = languageSupportForPreview(ctx, state, document.Language)
		}
		subView.SetLanguageSupport(support)
		subView.SetTranslationRecorder(state.Settings.RecordTranslation)
		templateName := document.Template
		if templateName == "" {
			templateName = "site/documents/default.html"
		}
		data := map[string]any{
			"Document": map[string]any{
				"ID": document.ID, "Path": document.Path, "Title": document.SeoTitle,
				"NavName": document.NavName, "Language": document.Language, "Published": false,
			},
			"Doc":        subView,
			"Navigation": navigation,
			"Subject":    document.EmailSubject,
			"Data":       map[string]any{},
			"Form":       previewForm(support),
			"SiteName":   state.Settings.ValueOf(ctx, "site_name"),
			"Year":       time.Now().Format("2006"),
		}
		pageName := templateName
		layoutName := "site/layout.html"
		resolution := state.DocumentControllers.ResolveFor(siteKey, templateName, document.Controller)
		if resolution.View != "" {
			pageName = resolution.View
		}
		if resolution.Layout != "" {
			layoutName = resolution.Layout
		}
		var html string
		if document.Type == core.DocumentTypeEmail && strings.HasPrefix(templateName, "site/emails/") {
			html, err = templates.RenderEmail(templateName, data)
		} else {
			html, err = templates.RenderLayout(layoutName, pageName, data)
		}
		if errors.Is(err, render.ErrTemplateMissing) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		return html, true, nil
	}
	return resolver
}

// wirePreviewLookups mirrors the lookup wiring of previewDocumentView
// for snippet/renderlet sub-views.
func wirePreviewLookups(view *render.DocumentView, state *service.AppState, scope previewScope) {
	access := scope.UserAccess
	view.SetImageRegionSupport(service.ImageRegionSupport(state, state.Config.SessionSecret, ""))
	view.SetAssetLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.Get(ctx, access, id)
	})
	view.SetAssetByPath(func(ctx context.Context, path string) (*core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.GetByPath(ctx, access, path)
	})
	view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.FolderImages(ctx, access, id)
	})
	view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.FolderAssets(ctx, access, id, recursive, kind)
	})
	view.SetDocumentLookup(func(ctx context.Context, id int64) (*core.Document, error) {
		return scope.one(state.Documents.Get(ctx, access, id))
	})
	view.SetDocumentByPath(func(ctx context.Context, path string) (*core.Document, error) {
		return scope.one(state.Documents.GetByPath(ctx, access, path))
	})
	view.SetDocumentChildren(func(ctx context.Context, parentID int64) ([]core.Document, error) {
		return scope.visible(state.Documents.ListChildren(ctx, access, parentID))
	})
}

// previewSite returns the website a document is shown on, like for its
// visitors, and the theme key (nil and "" without a website).
func previewSite(ctx context.Context, state *service.AppState, document *core.Document) (*core.Site, string, error) {
	website, err := state.Documents.SiteOfDocument(ctx, document)
	if err != nil || website == nil {
		return nil, "", err
	}
	return website, website.Key, nil
}

func siteIDOf(website *core.Site) int64 {
	if website == nil {
		return 0
	}
	return website.ID
}

// previewEngine resolves the template engine of a theme key (the default
// theme for documents without a site).
func previewEngine(themes *render.ThemeResolver, siteKey string) (*render.TemplateEngine, error) {
	if siteKey == "" {
		return themes.Default()
	}
	return themes.Engine(siteKey)
}

func previewDocumentView(ctx context.Context, state *service.AppState, templates *render.TemplateEngine, website *core.Site, scope previewScope, language string, rows []core.DocumentEditable, document *core.Document, editmode bool, assetURL render.AssetURL) *render.DocumentView {
	access := scope.UserAccess
	view := render.NewDocumentView(ctx, rows, state.Bricks, state.Editables, assetURL, editmode, previewObjects(state, access))
	if document != nil {
		scope.bindTrees(ctx, state, view, siteIDOf(website))
	}
	// The layout build (Vite) is served under /static/ from the public
	// static dir — same origin, so the preview shows the styled page.
	siteKey := ""
	if website != nil {
		siteKey = website.Key
	}
	view.SetLayoutAssets(layoutAssetsFor(state, siteKey))
	// Theme CSS shows in the studio preview; theme JS runs only on the
	// public site, never inside the studio.
	themeCSS, _ := render.ThemeAssets(state.Config.ThemesDir)
	view.SetThemeAssets(themeCSS, nil)
	view.SetSourcedSelectResolver(state.Objects.ResolveSourcedSelects)
	languages := languageSupportForPreview(ctx, state, language)
	view.SetSnippetResolver(snippetResolverFor(state, templates, scope, languages, assetURL))
	view.SetLanguageSupport(languages)
	view.SetBrickForm(render.BrickFormState{Preview: true, View: previewForm(languages)})
	if document != nil {
		view.SetDocumentTranslations(func(ctx context.Context) ([]core.Document, error) {
			return scope.visible(state.Documents.Translations(ctx, access, document.ID))
		})
	}
	view.SetTranslationRecorder(state.Settings.RecordTranslation)
	view.SetImageRegionSupport(service.ImageRegionSupport(state, state.Config.SessionSecret, ""))
	view.SetAssetLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.Get(ctx, access, id)
	})
	view.SetAssetByPath(func(ctx context.Context, path string) (*core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.GetByPath(ctx, access, path)
	})
	view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.FolderImages(ctx, access, id)
	})
	view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.FolderAssets(ctx, access, id, recursive, kind)
	})
	view.SetDocumentLookup(func(ctx context.Context, id int64) (*core.Document, error) {
		return scope.one(state.Documents.Get(ctx, access, id))
	})
	view.SetDocumentByPath(func(ctx context.Context, path string) (*core.Document, error) {
		return scope.one(state.Documents.GetByPath(ctx, access, path))
	})
	view.SetDocumentChildren(func(ctx context.Context, parentID int64) ([]core.Document, error) {
		return scope.visible(state.Documents.ListChildren(ctx, access, parentID))
	})
	view.SetPropertyResolver(func(ctx context.Context, key string) (*render.PropertyValue, error) {
		if state.ElementExtras == nil {
			return nil, fmt.Errorf("element extras unavailable")
		}
		if document == nil {
			return nil, nil
		}
		props, err := state.ElementExtras.ListProperties(ctx, access, "document", document.ID, document.Path)
		if err != nil {
			return nil, err
		}
		var found *core.ElementProperty
		for i := range props {
			if props[i].Key == key {
				found = &props[i]
				break
			}
		}
		if found == nil {
			return nil, nil
		}
		value := &render.PropertyValue{
			Key: found.Key, Type: found.Type, Data: found.Data, Inheritable: found.Inheritable,
		}
		id, ok := render.ParsePropertyID(found.Data)
		if !ok {
			return value, nil
		}
		value.ID = id
		switch found.Type {
		case "document":
			target, err := scope.one(state.Documents.Get(ctx, access, id))
			if err != nil || target == nil {
				return value, nil
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.DocumentTypeFolder
			if value.IsFolder {
				children, err := scope.visible(state.Documents.ListChildren(ctx, access, id))
				if err == nil {
					for _, child := range children {
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Key, Path: child.Path, Type: child.Type, Published: child.Published,
						})
					}
				}
			}
		case "asset":
			if state.Assets == nil {
				return value, nil
			}
			target, err := state.Assets.Get(ctx, access, id)
			if err != nil || target == nil {
				return value, nil
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.AssetTypeFolder
			if value.IsFolder {
				children, err := state.Assets.ListChildren(ctx, access, id)
				if err == nil {
					for _, child := range children {
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Filename, Path: child.Path, Type: child.Type,
						})
					}
				}
			}
		case "object":
			if state.Objects == nil {
				return value, nil
			}
			target, err := state.Objects.Get(ctx, access, id)
			if err != nil || target == nil || scope.shared && !target.Published {
				return value, nil
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.ObjectTypeFolder
			if value.IsFolder {
				children, err := state.Objects.ListChildren(ctx, access, id)
				if err == nil {
					for _, child := range children {
						if scope.shared && !child.Published {
							continue
						}
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Key, Path: child.Path, Type: child.Type, Published: child.Published,
						})
					}
				}
			}
		}
		return value, nil
	})
	return view
}

func apiBrickPreview(state *service.AppState) http.HandlerFunc {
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
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		var request struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "invalid", "Invalid block preview.", nil)
			return
		}
		// The preview renders client data outside the save pipeline;
		// wysiwyg-shaped values ({ "text": "<html>" }) go through the
		// shared allowlist sanitizer first.
		if sanitized, ok := sanitizePreviewData(request.Data).(map[string]any); ok {
			request.Data = sanitized
		}
		kind := request.Type
		if state.Bricks == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Bricks are not available.", nil)
			return
		}
		if _, ok := state.Bricks.Type(kind); !ok {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Brick type not found.", nil)
			return
		}
		website, _, err := previewSite(r.Context(), state, document)
		if err != nil {
			respondError(w, r, err)
			return
		}
		view := previewDocumentView(r.Context(), state, nil, website, previewScope{UserAccess: access}, document.Language, nil, document, true, previewAssetURL)
		result, err := view.Editable().Brick(kind, request.Data)
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		writeJSON(w, http.StatusOK, map[string]string{"html": string(result)})
	}
}

// sanitizePreviewData walks preview payloads and sanitizes wysiwyg
// shaped values ({ "text": "<html>" }) with the shared allowlist.
func sanitizePreviewData(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		if text, ok := typed["text"].(string); ok {
			typed["text"] = htmlsan.Sanitize(text)
		}
		for key, item := range typed {
			typed[key] = sanitizePreviewData(item)
		}
		return typed
	case []any:
		for index, item := range typed {
			typed[index] = sanitizePreviewData(item)
		}
		return typed
	default:
		return value
	}
}

// previewAssetURL uses the protected thumbnail endpoint for named presets.
func previewAssetURL(assetID, thumbnail string) string {
	if thumbnail == render.AssetContentURL {
		return "/admin/api/v1/assets/" + assetID + "/content"
	}
	if thumbnail != "" {
		return "/admin/api/v1/assets/" + assetID + "/thumb/" + url.PathEscape(thumbnail)
	}
	return "/admin/api/v1/assets/" + assetID + "/content"
}

// overlayDraftEditables replaces editable data by name with the draft's
// values, keeping the types of existing rows and appending draft-only
// rows (the own autosave draft over the working chain).
func overlayDraftEditables(rows []core.DocumentEditable, draft []core.DocumentEditable) []core.DocumentEditable {
	merged := make([]core.DocumentEditable, len(rows), len(rows)+len(draft))
	copy(merged, rows)
	index := make(map[string]int, len(merged)+len(draft))
	for i, row := range merged {
		index[row.Name] = i
	}
	for _, row := range draft {
		if i, ok := index[row.Name]; ok {
			merged[i].Data = row.Data
			continue
		}
		index[row.Name] = len(merged)
		merged = append(merged, row)
	}
	return merged
}

// previewForm is the disabled .Form of studio previews (forms render
// without token, honeypot or captcha and cannot be submitted).
func previewForm(languages render.LanguageSupport) *formview.View {
	preview := formview.NewPreview()
	preview.Configure(siteform.Locale{
		Language:    languages.Language,
		Translate:   func(key string) string { return languages.Lookup("messages", key) },
		TranslateIn: languages.Lookup,
	}, nil, nil)
	return preview
}
