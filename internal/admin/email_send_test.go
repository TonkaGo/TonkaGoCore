package admin_test

// Email sending: SMTP round-trip against a local TCP fake, debug
// redirect and the log (DB-backed API tests).

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// newTestMailService points the mail service at the given host:port
// and reads documents from the same test database.
func newTestMailService(t *testing.T, state *service.AppState, hostPort, from, debugTo string) *service.MailService {
	t.Helper()
	queries := sqlc.New(state.Pool)
	documents := service.NewDocumentService(store.NewDocuments(state.Pool, queries), store.NewVersions(queries))
	config := service.Config{SMTPHost: hostPort, SMTPFrom: from, MailDebugTo: debugTo}
	return service.NewMailService(config, mail.NewSender(), newTestEmailLogs(t), nil, documents)
}

// testEmailLogStore remembers the log in memory (the test asserts the
// API responses; the store-level persistence lives in store tests).
type testEmailLogStore struct {
	mu      sync.Mutex
	entries []store.EmailLogEntry
}

func (s *testEmailLogStore) Insert(ctx context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error) {
	entry.ID = int64(len(s.entries) + 1)
	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.mu.Unlock()
	return entry, nil
}

func (s *testEmailLogStore) List(ctx context.Context) ([]store.EmailLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.EmailLogEntry{}, s.entries...), nil
}

func newTestEmailLogs(t *testing.T) service.EmailLogStore {
	t.Helper()
	return &testEmailLogStore{}
}

func TestAPIEmailSend(t *testing.T) {
	// Local fake SMTP server (no TLS/auth): records the dialogue.
	var mu sync.Mutex
	var received []string
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				_, _ = conn.Write([]byte("220 fake ready\r\n"))
				reader := bufio.NewReader(conn)
				inData := false
				for {
					line, readErr := reader.ReadString('\n')
					if readErr != nil {
						return
					}
					trimmed := strings.TrimSpace(line)
					mu.Lock()
					received = append(received, trimmed)
					mu.Unlock()
					if inData {
						// The dot terminates the message body; everything
						// before it is message content (recorded, silent).
						if trimmed == "." {
							inData = false
							_, _ = conn.Write([]byte("250 queued\r\n"))
						}
						continue
					}
					switch {
					case strings.HasPrefix(strings.ToUpper(trimmed), "QUIT"):
						_, _ = conn.Write([]byte("221 bye\r\n"))
						return
					case strings.ToUpper(trimmed) == "DATA":
						inData = true
						_, _ = conn.Write([]byte("354 go ahead\r\n"))
					default:
						_, _ = conn.Write([]byte("250 ok\r\n"))
					}
				}
			}()
		}
	}()

	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Point the mail service at the fake (publish right required).
	_ = handler
	state.Mails = newTestMailService(t, state, listener.Addr().String(), "newsletter@example.com", "")

	// An email document with body and envelope.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "key": "newsletter", "type": "email",
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	idPath := "/admin/api/v1/documents/" + itoa(documentID)
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, idPath+"/settings", token, map[string]any{
		"email_subject": "Mai-News", "email_from": "sender@example.com",
		"email_to": "reader@example.com, second@example.com",
	})
	if code != http.StatusOK {
		t.Fatalf("settings = %d", code)
	}
	code, published := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/publish", token, map[string]any{
		"editables": []map[string]any{
			{"name": "body", "type": "wysiwyg", "data": map[string]any{"text": "<p>Neuigkeiten</p>"}},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, published)
	}

	// Send it.
	code, sent := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/email/send", token, map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("send = %d, %v", code, sent)
	}
	if apiMap(t, sent)["status"] != "sent" {
		t.Fatalf("send result = %v", sent)
	}

	// The fake saw the envelope and the HTML body.
	mu.Lock()
	dialogue := strings.Join(received, "\n")
	mu.Unlock()
	if !strings.Contains(dialogue, "MAIL FROM:<sender@example.com>") {
		t.Fatalf("envelope from missing: %q", dialogue)
	}
	if !strings.Contains(dialogue, "RCPT TO:<reader@example.com>") || !strings.Contains(dialogue, "RCPT TO:<second@example.com>") {
		t.Fatalf("recipients missing: %q", dialogue)
	}
	// The subject travels plain; the HTML body travels base64-encoded
	// (Content-Transfer-Encoding) and the fallback wrapper carries the
	// encoded subject headline.
	if !strings.Contains(dialogue, "Subject: Mai-News") || !strings.Contains(dialogue, "PGh0bWw+") {
		t.Fatalf("body missing: %q", dialogue)
	}

	// The log lists the attempt (settings.manage).
	code, logBody := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/emails", "", nil)
	if code != http.StatusOK {
		t.Fatalf("log = %d", code)
	}
	rows, _ := logBody.([]any)
	if len(rows) != 1 {
		t.Fatalf("log rows = %v", logBody)
	}

	// A test send goes only to the test address (debug redirect).
	code, sent = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/email/send", token, map[string]any{
		"test_to": "preview@example.com",
	})
	if code != http.StatusOK || apiMap(t, sent)["status"] != "sent" {
		t.Fatalf("test send = %d, %v", code, sent)
	}
	mu.Lock()
	dialogue = strings.Join(received, "\n")
	mu.Unlock()
	if !strings.Contains(dialogue, "RCPT TO:<preview@example.com>") {
		t.Fatalf("test recipient missing: %q", dialogue)
	}
}
