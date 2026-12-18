package web

import (
	"errors"
	"fmt"
	"html"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	controllersite "github.com/tonkago/tonkago/site"
)

func (s *SiteRenderer) newsletterAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.State.NewsletterConsents == nil {
			http.Error(w, "newsletter unavailable", http.StatusServiceUnavailable)
			return
		}
		title, path := "Newsletter-Anmeldung bestätigen", "/_tonkago/newsletter/confirm"
		if action == "unsubscribe" {
			title, path = "Newsletter abbestellen", "/_tonkago/newsletter/unsubscribe"
		}
		if r.Method == http.MethodGet {
			tokens := r.URL.Query()["token"]
			if len(tokens) != 1 || len(tokens[0]) != 43 {
				http.Error(w, "Ungültiger Link", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<!doctype html><html lang="de"><head><meta charset="utf-8"><title>%s</title></head><body><h1>%s</h1><form method="post" action="%s"><input type="hidden" name="token" value="%s"><button type="submit">%s</button></form></body></html>`,
				title, title, path, html.EscapeString(tokens[0]), title)
			return
		}
		if !s.allowNewsletterAction(w, r) {
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/x-www-form-urlencoded" {
			http.Error(w, "unsupported form encoding", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if err := r.ParseForm(); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "form too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "invalid form", http.StatusBadRequest)
			}
			return
		}
		tokens := r.PostForm["token"]
		if len(tokens) != 1 {
			http.Error(w, "Ungültiger Link", http.StatusBadRequest)
			return
		}
		var applied bool
		if action == "unsubscribe" {
			applied, err = s.State.NewsletterConsents.Unsubscribe(r.Context(), tokens[0])
		} else {
			applied, err = s.State.NewsletterConsents.Confirm(r.Context(), tokens[0])
		}
		if errors.Is(err, core.ErrInvalid) || err == nil && !applied {
			http.Error(w, "Link ungültig, abgelaufen oder bereits verwendet.", http.StatusBadRequest)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "newsletter action failed", "error", err)
			http.Error(w, "newsletter action unavailable", http.StatusServiceUnavailable)
			return
		}
		event := "newsletter.confirmed"
		if action == "unsubscribe" {
			event = "newsletter.unsubscribed"
		}
		controllersite.EmitHostEvent(r.Context(), event, nil)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if action == "unsubscribe" {
			_, _ = fmt.Fprintln(w, "Sie wurden abgemeldet.")
		} else {
			_, _ = fmt.Fprintln(w, "Ihre Anmeldung wurde bestätigt.")
		}
	}
}

func (s *SiteRenderer) allowNewsletterAction(w http.ResponseWriter, r *http.Request) bool {
	security, err := s.formSecurity()
	if err != nil || s.State.FormLimits == nil || s.State.Config.FormRateLimit < 1 || s.State.Config.FormRateWindow < 1 {
		slog.ErrorContext(r.Context(), "newsletter protection unavailable", "error", err)
		http.Error(w, "newsletter protection unavailable", http.StatusServiceUnavailable)
		return false
	}
	client, err := service.FormClientIP(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), s.State.Config.TrustedProxies)
	if err != nil {
		http.Error(w, "invalid client address", http.StatusBadRequest)
		return false
	}
	allowed, until, err := s.State.FormLimits.Consume(r.Context(), security.RateKey(client, 0), s.State.Config.FormRateLimit, s.State.Config.FormRateWindow)
	if err != nil {
		slog.ErrorContext(r.Context(), "newsletter rate limit failed", "error", err)
		http.Error(w, "newsletter protection unavailable", http.StatusServiceUnavailable)
		return false
	}
	if !allowed {
		seconds := int(time.Until(until).Seconds()) + 1
		if seconds < 1 {
			seconds = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return false
	}
	return true
}
