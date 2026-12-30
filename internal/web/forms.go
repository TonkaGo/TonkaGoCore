package web

import (
	"errors"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/internal/formview"
	siteform "github.com/TonkaGo/TonkaGoCore/site/form"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/site"
)

const formBodyLimit = 64 * 1024

// formView is the .Form value of page templates.
type formView = formview.View

// formAsset serves the embedded form script or stylesheet.
func formAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := siteform.Assets.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(data)
	}
}

func documentTemplate(document *core.Document) string {
	if document.Template == "" {
		return "site/documents/default.html"
	}
	return document.Template
}

func (s *SiteRenderer) formSecurity() (*service.FormSecurity, error) {
	return service.NewFormSecurity(s.State.Config.SessionSecret)
}

func (s *SiteRenderer) formCookieName() string {
	if s.State.Config.CookieSecure {
		return "__Host-tonkago-form"
	}
	return "tonkago-form"
}

// flashCookieName is the one-shot success message cookie (signed by
// FormSecurity, cleared after the next read).
func (s *SiteRenderer) flashCookieName() string {
	if s.State.Config.CookieSecure {
		return "__Host-tonkago-flash"
	}
	return "tonkago-flash"
}

// setFlashCookie signs the message into a short-lived cookie before the
// redirect; the next GET shows it under .Form.Flash.
func (s *SiteRenderer) setFlashCookie(w http.ResponseWriter, message string, now time.Time) {
	security, err := s.formSecurity()
	if err != nil {
		slog.Warn("flash message not stored", "error", err)
		return
	}
	value, err := security.SignFlash(message, now)
	if err != nil {
		slog.Warn("flash message not stored", "error", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.flashCookieName(), Value: value, Path: "/", HttpOnly: true,
		Secure: s.State.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(service.FlashLifetime().Seconds()),
	})
}

// readFlash verifies the flash cookie, returns the message and clears
// the cookie for the response.
func (s *SiteRenderer) readFlash(w http.ResponseWriter, r *http.Request) (string, bool) {
	clear := func() {
		http.SetCookie(w, &http.Cookie{
			Name: s.flashCookieName(), Value: "", Path: "/", HttpOnly: true,
			Secure: s.State.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
		})
	}
	cookie, err := r.Cookie(s.flashCookieName())
	if err != nil || cookie.Value == "" {
		return "", false
	}
	security, err := s.formSecurity()
	if err != nil {
		clear()
		return "", false
	}
	message, ok := security.VerifyFlash(cookie.Value, time.Now())
	if !ok {
		clear()
		return "", false
	}
	clear()
	return message, true
}

func (s *SiteRenderer) issueForm(w http.ResponseWriter, r *http.Request, document *core.Document) (*formView, error) {
	security, err := s.formSecurity()
	if err != nil {
		return nil, err
	}
	nonce := ""
	if cookie, cookieErr := r.Cookie(s.formCookieName()); cookieErr == nil {
		nonce = cookie.Value
	}
	nonce, token, err := security.IssueToken(nonce, r.Host, document.ID, time.Now())
	if err != nil {
		return nil, err
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.formCookieName(), Value: nonce, Path: "/", HttpOnly: true,
		Secure: s.State.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 7200,
	})
	return &formView{Token: token, Values: url.Values{}, Errors: map[string]string{}}, nil
}

func (s *SiteRenderer) submitForm(w http.ResponseWriter, r *http.Request, live *publishedDocument, currentSite *core.Site) {
	w.Header().Set("Cache-Control", "no-store")
	pageForm := live.Document.Type == core.DocumentTypeDocument && s.State.DocumentControllers.HasFormResolved(themeSiteKey(currentSite), documentTemplate(live.Document), live.Document.Controller)
	var brickForms map[string]site.BrickInstance
	if live.Document.Type == core.DocumentTypeDocument {
		brickForms = s.brickForms(live.Editables)
	}
	if !pageForm && len(brickForms) == 0 {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	security, err := s.formSecurity()
	if err != nil || s.State.FormLimits == nil || s.State.Config.FormRateLimit < 1 || s.State.Config.FormRateWindow < 1 {
		slog.ErrorContext(r.Context(), "form protection unavailable", "error", err)
		http.Error(w, "form protection unavailable", http.StatusServiceUnavailable)
		return
	}
	client, err := service.FormClientIP(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), s.State.Config.TrustedProxies)
	if err != nil {
		http.Error(w, "invalid client address", http.StatusBadRequest)
		return
	}
	allowed, until, err := s.State.FormLimits.Consume(r.Context(), security.RateKey(client, live.Document.ID),
		s.State.Config.FormRateLimit, s.State.Config.FormRateWindow)
	if err != nil {
		slog.ErrorContext(r.Context(), "form rate limit failed", "error", err)
		http.Error(w, "form protection unavailable", http.StatusServiceUnavailable)
		return
	}
	if !allowed {
		seconds := int(time.Until(until).Seconds()) + 1
		if seconds < 1 {
			seconds = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, "unsupported form encoding", http.StatusUnsupportedMediaType)
		return
	}
	var parseErr error
	switch mediaType {
	case "application/x-www-form-urlencoded":
		r.Body = http.MaxBytesReader(w, r.Body, formBodyLimit)
		parseErr = r.ParseForm()
	case "multipart/form-data":
		// Uploads (form.File): the whole request is capped; parts
		// beyond 8 MiB spill to temporary files removed afterwards.
		uploadMax := s.State.Config.FormUploadMax
		if uploadMax < 1 {
			uploadMax = 20 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, uploadMax+formBodyLimit)
		parseErr = r.ParseMultipartForm(8 << 20)
		if r.MultipartForm != nil {
			defer func() { _ = r.MultipartForm.RemoveAll() }()
		}
	default:
		http.Error(w, "unsupported form encoding", http.StatusUnsupportedMediaType)
		return
	}
	if parseErr != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(parseErr, &tooLarge) {
			http.Error(w, "form too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid form", http.StatusBadRequest)
		}
		return
	}
	cookie, cookieErr := r.Cookie(s.formCookieName())
	tokens := r.PostForm["_csrf"]
	if cookieErr != nil || len(tokens) != 1 || !security.VerifyToken(cookie.Value, tokens[0], r.Host, live.Document.ID, time.Now()) {
		http.Error(w, "invalid form token", http.StatusForbidden)
		return
	}
	values := r.PostForm
	postedToken := tokens[0]
	delete(values, "_csrf")
	// A brick form names its brick (_brick, printed by .Form.Hidden);
	// it must be a placed brick of this page with a submit handler.
	brickID := ""
	if submitted, present := values["_brick"]; present {
		delete(values, "_brick")
		if len(submitted) == 1 {
			brickID = strings.TrimSpace(submitted[0])
		}
		if _, ok := brickForms[brickID]; !ok {
			http.Error(w, "unknown brick form", http.StatusBadRequest)
			return
		}
	} else if !pageForm {
		http.Error(w, "unknown form", http.StatusBadRequest)
		return
	}
	var files map[string][]*multipart.FileHeader
	if r.MultipartForm != nil {
		files = r.MultipartForm.File
	}
	formLanguages := s.languageSupport(r.Context(), live.Document.Language)
	if s.State.Objects == nil {
		slog.ErrorContext(r.Context(), "form object service unavailable")
		http.Error(w, "form service unavailable", http.StatusServiceUnavailable)
		return
	}
	formEditables, formBricks := service.ControllerEditableData(live.Editables)
	flowIDs := s.readFlowIDs(r)
	captcha := s.State.Captcha.Current(r.Context())
	request := site.DocumentFormRequest{
		Document:   s.controllerDocumentInfo(r.Context(), currentSite, documentTemplate(live.Document), live.Document),
		DocumentID: live.Document.ID, Path: live.Document.Path, Language: live.Document.Language, SiteKey: themeSiteKey(currentSite),
		RequestPath: r.URL.EscapedPath(), Values: values, Files: files, Objects: service.NewPageObjectCreator(s.State.Objects, live.Document.Language),
		Assets:      service.NewPageAssetCreator(s.State.Assets),
		Guard:       formGuard{security: security, token: postedToken, host: r.Host, client: client, captcha: captcha, now: time.Now()},
		Translate:   func(key string) string { return formLanguages.Lookup("messages", key) },
		TranslateIn: formLanguages.Lookup,
		Flows:       s.loadFlows(r, flowIDs),
		Email:       service.NewPageEmailSender(s.State.Mails),
		Newsletter:  s.newsletterSubscriber(currentSite),
		Editables:   formEditables, Bricks: formBricks,
	}
	captchaField := ""
	if captcha != nil {
		captchaField = captcha.ResponseField()
	}
	parts, err := submissionParts(postedToken, brickID, captchaField, values, files)
	if err != nil {
		slog.ErrorContext(r.Context(), "form upload unreadable", "error", err)
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	claim := submissionClaim{limits: s.State.FormLimits, key: security.SubmissionKey(parts...)}
	first, err := claim.claim(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "form submission not claimed", "error", err)
		http.Error(w, "form protection unavailable", http.StatusServiceUnavailable)
		return
	}
	if !first {
		s.answerRepeated(w, r, claim, live.Document, brickID)
		return
	}
	var result site.FormResult
	if brickID != "" {
		brick := brickForms[brickID]
		result, err = site.RunBrickSubmit(r.Context(), request, brick, s.State.BrickSubmits[brick.Type])
	} else {
		result, err = s.State.DocumentControllers.ExecuteFormResolved(r.Context(), themeSiteKey(currentSite), documentTemplate(live.Document), live.Document.Controller, request)
	}
	if err == nil && len(result.Errors) > 0 {
		claim.release(r.Context())
	} else {
		claim.finish(r.Context(), err == nil)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "form controller failed", "error", err)
		var deliveryUnknown *site.DeliveryUnknown
		if errors.As(err, &deliveryUnknown) {
			http.Error(w, messages.Localize(r.Header.Get("Accept-Language"), "Email delivery uncertain; retrying may create a duplicate."), http.StatusBadGateway)
			return
		}
		http.Error(w, messages.Localize(r.Header.Get("Accept-Language"), "Form processing failed; an action may already have been executed."), http.StatusInternalServerError)
		return
	}
	if len(result.Errors) > 0 {
		if result.Redirect != "" {
			slog.ErrorContext(r.Context(), "form controller returned errors and a redirect")
			http.Error(w, "form processing failed", http.StatusInternalServerError)
			return
		}
		view, err := s.issueForm(w, r, live.Document)
		if err != nil {
			slog.ErrorContext(r.Context(), "form token creation failed", "error", err)
			http.Error(w, "form protection unavailable", http.StatusServiceUnavailable)
			return
		}
		view.Values, view.Errors, view.Brick = values, result.Errors, brickID
		// The page controller may refuse the page by now (redirect, 404).
		response := site.NewResponse()
		html, err := s.renderDocumentPage(r, live.Document, live.Editables, currentSite, view, response)
		if err != nil {
			slog.ErrorContext(r.Context(), "form render failed", "error", err)
			http.Error(w, "form processing failed", http.StatusInternalServerError)
			return
		}
		if response.Handled() {
			// After a POST the visitor must follow with a GET.
			if target, _, ok := response.RedirectTarget(); ok {
				response.Redirect(target, http.StatusSeeOther)
			}
			s.writeHandled(w, r, currentSite, response)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(html))
		return
	}
	target := result.Redirect
	if target == "" {
		target = r.URL.EscapedPath()
	}
	if err := validateFormRedirect(target); err != nil {
		slog.ErrorContext(r.Context(), "invalid form redirect", "error", err)
		http.Error(w, "form processing failed", http.StatusInternalServerError)
		return
	}
	if result.Flash != "" {
		message := result.Flash
		if brickID != "" {
			message = brickFlash(brickID, message)
		}
		s.setFlashCookie(w, message, time.Now())
	}
	s.writeFlows(r.Context(), w, flowIDs, result.Flows)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// newsletterSubscriber is the subscriber of the newsletter bundle for
// the resolved site (nil without a bundle.NewsletterProvider).
func (s *SiteRenderer) newsletterSubscriber(currentSite *core.Site) site.NewsletterSubscriber {
	if s.State.NewsletterSubscriber == nil || currentSite == nil {
		return nil
	}
	return s.State.NewsletterSubscriber(currentSite.ID)
}

func validateFormRedirect(target string) error {
	parsed, err := url.Parse(target)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") ||
		strings.HasPrefix(parsed.Path, "//") || strings.ContainsAny(target, "\\\r\n") ||
		strings.ContainsAny(parsed.Path, "\\\r\n") {
		return fmt.Errorf("redirect must be a local absolute path")
	}
	return nil
}
