package admin

import (
	"bytes"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// SharePrefix is the public path of share links.
const SharePrefix = "/_tonkago/share/"

// ShareRouter serves share links to visitors without an account.
func ShareRouter(state *service.AppState, themes *render.ThemeResolver) http.Handler {
	mux := chi.NewRouter()
	mux.Get(SharePrefix+"{token}", shareOpen(state, themes))
	mux.Post(SharePrefix+"{token}", shareUnlock(state))
	mux.Get(SharePrefix+"{token}/file/{asset}/{signature}", shareFile(state))
	mux.Get(SharePrefix+"{token}/file/{asset}/{signature}/{size}", shareFile(state))
	return httpsec.Headers("SAMEORIGIN")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Cache-Control", "no-store")
		// The address is the key: other sites must not receive it.
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	}))
}

func shareCookieName(link core.ShareLink) string {
	return "tonkago_share_" + strconv.FormatInt(link.ID, 10)
}

// sharedLink resolves the link of the request or answers it. passed tells
// whether the visitor may see the content.
func sharedLink(state *service.AppState, w http.ResponseWriter, r *http.Request) (link core.ShareLink, access core.UserAccess, passed, ok bool) {
	link, access, err := state.ShareLinks.Open(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		shareFailed(w, r, err)
		return link, access, false, false
	}
	value := ""
	if cookie, err := r.Cookie(shareCookieName(link)); err == nil {
		value = cookie.Value
	}
	return link, access, state.ShareLinks.Passed(link, value), true
}

func shareFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
		sharePage(w, r, http.StatusNotFound, "This link is not valid or has expired.", false)
		return
	}
	slog.ErrorContext(r.Context(), "share link failed", "error", err)
	sharePage(w, r, http.StatusInternalServerError, "The content could not be loaded.", false)
}

func shareOpen(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link, access, passed, ok := sharedLink(state, w, r)
		if !ok {
			return
		}
		if !passed {
			sharePage(w, r, http.StatusOK, "", true)
			return
		}
		kind, id := service.ShareLinkElement(link)
		var err error
		if kind == core.ElementAsset {
			err = shareAsset(state, w, r, access, id)
		} else {
			err = shareDocument(state, themes, w, r, link, access, id)
		}
		if err != nil {
			shareFailed(w, r, err)
			return
		}
		if err := state.ShareLinks.Used(r.Context(), link); err != nil {
			slog.WarnContext(r.Context(), "share link use not counted", "error", err)
		}
	}
}

func shareDocument(state *service.AppState, themes *render.ThemeResolver, w http.ResponseWriter, r *http.Request, link core.ShareLink, access core.UserAccess, id int64) error {
	document, err := state.Documents.Get(r.Context(), access, id)
	if err != nil {
		return err
	}
	if document == nil {
		return core.ErrNotFound
	}
	// The saved working state, without the unsaved draft of an editor.
	editables, err := state.Documents.WorkingEditables(r.Context(), access, id)
	if err != nil {
		return err
	}
	base := SharePrefix + chi.URLParam(r, "token") + "/file/"
	html, err := renderDocumentPreview(r.Context(), state, themes, documentPreview{
		Access: access, Document: document, Editables: editables, Published: document.Published, Shared: true,
		AssetURL: func(assetID, size string) string {
			address := base + url.PathEscape(assetID) + "/" + state.ShareLinks.FileSignature(link, assetID, size)
			if size != "" && size != render.AssetContentURL {
				address += "/" + url.PathEscape(size)
			}
			return address
		},
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, html)
	return nil
}

func shareAsset(state *service.AppState, w http.ResponseWriter, r *http.Request, access core.UserAccess, id int64) error {
	asset, reader, err := state.Assets.OpenContent(r.Context(), access, id)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	httpsec.AssetHeaders(w.Header(), asset.MimeType, asset.Filename, r.URL.Query().Get("download") == "1")
	if seeker, ok := reader.(io.ReadSeeker); ok {
		// Range requests let browsers seek in videos.
		http.ServeContent(w, r, "", time.Time{}, seeker)
		return nil
	}
	_, _ = io.Copy(w, reader)
	return nil
}

// shareFile serves a file that a shared page shows. The page signs the
// address, other files stay closed.
func shareFile(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link, access, passed, ok := sharedLink(state, w, r)
		if !ok {
			return
		}
		assetID, size := chi.URLParam(r, "asset"), chi.URLParam(r, "size")
		allowed := state.ShareLinks.FileAllowed(link, assetID, size, chi.URLParam(r, "signature")) ||
			(size == "" && state.ShareLinks.FileAllowed(link, assetID, render.AssetContentURL, chi.URLParam(r, "signature")))
		id, err := strconv.ParseInt(assetID, 10, 64)
		if err != nil || !passed || !allowed {
			shareFailed(w, r, core.ErrNotFound)
			return
		}
		// The visitor may keep the file as long as the page is open.
		w.Header().Set("Cache-Control", "private, max-age=300")
		if size == "" {
			err = shareAsset(state, w, r, access, id)
		} else {
			err = shareThumbnail(state, w, r, access, id, size)
		}
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			shareFailed(w, r, err)
		}
	}
}

func shareThumbnail(state *service.AppState, w http.ResponseWriter, r *http.Request, access core.UserAccess, id int64, size string) error {
	config, err := state.Thumbnails.GetByName(r.Context(), size)
	if err != nil {
		return err
	}
	if config == nil {
		return core.ErrNotFound
	}
	region, err := service.ParseThumbnailRegion(state.Config.SessionSecret, id, config.Name, r.URL.Query())
	if errors.Is(err, core.ErrInvalid) {
		return core.ErrNotFound
	}
	if err != nil {
		return err
	}
	_, mimeType, reader, err := state.Assets.ThumbnailRegion(r.Context(), access, id, *config, region)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, reader)
	return nil
}

func shareUnlock(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link, _, passed, ok := sharedLink(state, w, r)
		if !ok {
			return
		}
		if !passed {
			r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
			if err := r.ParseForm(); err != nil {
				sharePage(w, r, http.StatusBadRequest, "The password is wrong.", true)
				return
			}
			valid, err := state.ShareLinks.Unlock(r.Context(), link, r.PostForm.Get("password"))
			if errors.Is(err, service.ErrShareThrottled) {
				w.Header().Set("Retry-After", "300")
				sharePage(w, r, http.StatusTooManyRequests, "Too many attempts. Try again in a few minutes.", true)
				return
			}
			if err != nil {
				shareFailed(w, r, err)
				return
			}
			if !valid {
				sharePage(w, r, http.StatusForbidden, "The password is wrong.", true)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: shareCookieName(link), Value: state.ShareLinks.Pass(link), Path: SharePrefix + chi.URLParam(r, "token"),
				Expires: link.ExpiresAt, HttpOnly: true, Secure: state.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
			})
		}
		http.Redirect(w, r, SharePrefix+chi.URLParam(r, "token"), http.StatusSeeOther)
	}
}

var sharePageTemplate = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="{{ .Language }}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{ .Title }}</title>
<style>
body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #f6f3ee; color: #2b2119; font: 1rem/1.5 system-ui, sans-serif; }
main { box-sizing: border-box; width: min(24rem, calc(100vw - 2rem)); padding: 1.5rem; background: #fff; border: 1px solid #e0d8ce; border-radius: .75rem; }
h1 { margin: 0 0 .75rem; font-size: 1.15rem; }
label { display: block; margin-bottom: .25rem; }
input, button { box-sizing: border-box; width: 100%; padding: .6rem .75rem; border: 1px solid #857565; border-radius: .5rem; font: inherit; }
button { margin-top: .75rem; border-color: #8a4b18; background: #8a4b18; color: #fff; cursor: pointer; }
:focus-visible { outline: 3px solid #d99a5f; outline-offset: 2px; }
[role=alert] { margin: 0 0 .75rem; color: #8a1f1f; }
</style>
</head>
<body><main>
<h1>{{ .Title }}</h1>
{{ if .Message }}<p role="alert">{{ .Message }}</p>{{ end }}
{{ if .Form }}<form method="post"><label for="password">{{ .Password }}</label><input id="password" name="password" type="password" required maxlength="128" autocomplete="off" autofocus><button>{{ .Open }}</button></form>{{ end }}
</main></body></html>
`))

// sharePage shows a message or asks for the password.
func sharePage(w http.ResponseWriter, r *http.Request, status int, message string, form bool) {
	language := messages.Match(r.Header.Get("Accept-Language"))
	t := func(text string) string { return messages.Localize(language, text) }
	var page bytes.Buffer
	data := map[string]any{"Language": language, "Title": t("Shared content"), "Form": form, "Password": t("Password"), "Open": t("Open")}
	if message != "" {
		data["Message"] = t(message)
	}
	if err := sharePageTemplate.Execute(&page, data); err != nil {
		slog.ErrorContext(r.Context(), "share page", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'")
	w.WriteHeader(status)
	_, _ = w.Write(page.Bytes())
}
