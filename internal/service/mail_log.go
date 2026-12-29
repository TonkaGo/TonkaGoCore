package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Mail log details: the log keeps the envelope, the parameters handed to
// the template and the HTML that was sent. Whoever reads the log must not
// be able to use it as a key: passwords, tokens and one-time links
// (confirm, unsubscribe, reset) are masked before the entry is stored,
// and login codes are never stored at all.

const (
	mailLogMask      = "•••"
	mailLogMaxHTML   = 1 << 20
	mailLogMaxParams = 256 << 10
	mailLogMaxText   = 4000
	// DefaultMailLogKeep is the number of mails the log keeps unless the
	// setting versions.keep_steps_emails names another one.
	DefaultMailLogKeep = 100000
)

var (
	mailLogSecretKey = regexp.MustCompile(`(?i)^(code|pin|otp)$|token|secret|passwor[dt]|passwd|kennwort|geheim|api[-_]?key|authorization|cookie|session[-_]?id|csrf|bearer|private[-_]?key|(login|verification|auth)_?code`)
	mailLogURL       = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
	mailLogToken     = regexp.MustCompile(`^[A-Za-z0-9_-]{24,}$`)
)

// mailLogDetails is what the log stores besides the message itself.
type mailLogDetails struct {
	params map[string]any
	// hideContent keeps parameters and HTML out of the log (login codes).
	hideContent bool
}

// mailLogContent returns params, HTML and the subject as they are
// stored (the subject is masked with the same replacer as the rest).
func mailLogContent(message mail.Message, details mailLogDetails) (json.RawMessage, string, string) {
	if details.hideContent {
		return json.RawMessage(`{}`), "", storableText(message.Subject)
	}
	params := map[string]any{}
	for key, value := range details.params {
		params[key] = plainJSON(value)
	}
	secrets := map[string]bool{}
	collectParamSecrets(params, secrets)
	collectURLSecrets(message.ListUnsubscribe, secrets)
	collectURLSecrets(message.HTMLBody, secrets)
	// Match the longest value first when two credentials share a prefix.
	keys := slices.SortedFunc(maps.Keys(secrets), func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, len(secrets)*2)
	for _, secret := range keys {
		pairs = append(pairs, secret, mailLogMask)
	}
	mask := strings.NewReplacer(pairs...)

	encoded, err := json.Marshal(maskParams(params, mask))
	if err != nil || len(encoded) > mailLogMaxParams {
		encoded = []byte(`{"_note":"parameters too large for the log"}`)
	}
	body := storableText(mask.Replace(message.HTMLBody))
	if len(body) > mailLogMaxHTML {
		body = strings.ToValidUTF8(body[:mailLogMaxHTML], "")
	}
	return encoded, body, storableText(mask.Replace(message.Subject))
}

// scalarString renders a scalar template value (string, number, bool)
// so a secret-keyed value that is not a string, such as a numeric code,
// can still be masked.
func scalarString(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// plainJSON reduces a template value to plain JSON types.
func plainJSON(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("(%T)", value)
	}
	var out any
	if json.Unmarshal(encoded, &out) != nil {
		return fmt.Sprintf("(%T)", value)
	}
	return out
}

func collectParamSecrets(value any, secrets map[string]bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, entry := range typed {
			if mailLogSecretKey.MatchString(key) {
				// Collect the printed form of any scalar (string, number
				// or bool) under a secret key. Short values are skipped so
				// they cannot mask unrelated text of the mail.
				if text, ok := scalarString(entry); ok && len(text) >= 6 {
					secrets[text] = true
				}
				continue
			}
			collectParamSecrets(entry, secrets)
		}
	case []any:
		for _, entry := range typed {
			collectParamSecrets(entry, secrets)
		}
	case string:
		collectURLSecrets(typed, secrets)
	}
}

// collectURLSecrets finds token-like path segments and query values in
// the links of a text.
func collectURLSecrets(text string, secrets map[string]bool) {
	for _, raw := range mailLogURL.FindAllString(text, -1) {
		target, err := url.Parse(strings.ReplaceAll(raw, "&amp;", "&"))
		if err != nil {
			continue
		}
		parts := append(strings.Split(target.Path, "/"), target.Fragment)
		if target.User != nil {
			secrets[raw] = true
		}
		for name, values := range target.Query() {
			if mailLogSecretKey.MatchString(name) {
				for _, value := range values {
					if value != "" {
						secrets[raw] = true
						if len(value) >= 6 {
							secrets[value] = true
							secrets[url.QueryEscape(value)] = true
						}
					}
				}
			}
			parts = append(parts, values...)
		}
		for _, part := range parts {
			if mailLogToken.MatchString(part) && strings.ContainsAny(part, "0123456789") {
				secrets[part] = true
			}
		}
	}
}

func maskParams(value any, mask *strings.Replacer) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, entry := range typed {
			if mailLogSecretKey.MatchString(key) && entry != nil && entry != "" {
				out[storableText(key)] = mailLogMask
				continue
			}
			out[storableText(key)] = maskParams(entry, mask)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, entry := range typed {
			out[index] = maskParams(entry, mask)
		}
		return out
	case string:
		text := storableText(mask.Replace(typed))
		if runes := []rune(text); len(runes) > mailLogMaxText {
			text = string(runes[:mailLogMaxText]) + "…"
		}
		return text
	}
	return value
}

// storableText drops what PostgreSQL rejects in text and jsonb.
func storableText(text string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
}

func mailLogAttachments(attachments []mail.Attachment) []store.EmailLogAttachment {
	out := make([]store.EmailLogAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		out = append(out, store.EmailLogAttachment{
			Name: storableText(attachment.Filename), Type: storableText(attachment.ContentType), Size: len(attachment.Data),
		})
	}
	return out
}

// MailLogRetention is the effective retention of the mail log: the
// newest Keep mails, and every mail younger than Days (0 = only Keep).
type MailLogRetention struct {
	Keep int
	Days int
}

// SetLogRetention wires the retention (settings versions.keep_*_emails).
func (s *MailService) SetLogRetention(provider func(ctx context.Context) MailLogRetention) {
	s.retention = provider
}

// CleanupLog deletes the log entries beyond the retention.
func (s *MailService) CleanupLog(ctx context.Context) (int64, error) {
	retention := MailLogRetention{}
	if s.retention != nil {
		retention = s.retention(ctx)
	}
	if retention.Keep < 1 {
		retention.Keep = DefaultMailLogKeep
	}
	return s.logs.DeleteOld(ctx, int64(retention.Keep), time.Now().AddDate(0, 0, -max(retention.Days, 0)))
}

// ListLog returns log entries without their content, newest first
// (settings.manage), and the number of matching entries.
func (s *MailService) ListLog(ctx context.Context, access core.UserAccess, filter store.EmailLogFilter) ([]store.EmailLogEntry, int64, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, 0, core.ErrForbidden
	}
	if filter.Limit < 1 || filter.Limit > 500 {
		filter.Limit = 100
	}
	return s.logs.List(ctx, filter)
}

// LogEntry returns one entry with parameters and HTML (settings.manage).
func (s *MailService) LogEntry(ctx context.Context, access core.UserAccess, id int64) (*store.EmailLogEntry, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, core.ErrForbidden
	}
	entry, err := s.logs.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, core.ErrNotFound
	}
	return entry, nil
}
