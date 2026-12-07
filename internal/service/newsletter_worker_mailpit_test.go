package service

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	netmail "net/mail"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterWorkerMailpit(t *testing.T) {
	smtpAddress, apiAddress := os.Getenv("TEST_MAILPIT_SMTP"), os.Getenv("TEST_MAILPIT_API")
	if smtpAddress == "" || apiAddress == "" {
		t.Skip("isolated Mailpit is not configured")
	}
	host, _, err := net.SplitHostPort(smtpAddress)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("TEST_MAILPIT_SMTP must use a loopback address")
	}
	apiURL, err := url.Parse(apiAddress)
	if err != nil || apiURL.Scheme != "http" || net.ParseIP(apiURL.Hostname()) == nil || !net.ParseIP(apiURL.Hostname()).IsLoopback() {
		t.Fatal("TEST_MAILPIT_API must use a loopback HTTP address")
	}

	db := dbtest.New(t)
	var document, class, object, consent int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'newsletter-mailpit', '/newsletter-mailpit', 'email', true) RETURNING id`).Scan(&document); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('newsletter_mailpit', 'Newsletter Mailpit', '{}') RETURNING id`).Scan(&class); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO objects (key, path, type, class_id)
		VALUES ('subscriber', '/subscriber', 'object', $1) RETURNING id`, class).Scan(&object); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at)
		VALUES (1, 'recipient@example.test', 'confirmed', 'Updates', now()) RETURNING id`).Scan(&consent); err != nil {
		t.Fatal(err)
	}
	placeholder := strings.Repeat("x", 43)
	queue := store.NewNewsletterQueue(db.Pool, db.Queries())
	_, err = queue.Create(db.Ctx, 1, document, nil, []store.NewsletterSnapshot{{
		ConsentID: consent, ObjectID: object, Recipient: "recipient@example.test", Sender: "sender@example.test",
		Subject: "Newsletter worker isolated test", HTMLBody: `<p>Frozen recipient content</p><a href="http://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`,
		UnsubscribePlaceholder: placeholder,
	}})
	if err != nil {
		t.Fatal(err)
	}
	mails := NewMailService(Config{SMTPHost: smtpAddress}, mail.NewSender(), store.NewEmailLogs(db.Queries()), nil, nil)
	if processed, err := NewNewsletterWorker(queue, mails).ProcessOne(db.Ctx, 60); err != nil || !processed {
		t.Fatalf("process newsletter: processed=%v error=%v", processed, err)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		t.Fatalf("Mailpit list status: %d", response.StatusCode)
	}
	var messages struct {
		Messages []struct{ ID, Subject string }
	}
	err = json.NewDecoder(response.Body).Decode(&messages)
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var messageID string
	for _, message := range messages.Messages {
		if message.Subject == "Newsletter worker isolated test" {
			if messageID != "" {
				t.Fatal("duplicate newsletter delivery")
			}
			messageID = message.ID
		}
	}
	if messageID == "" {
		t.Fatal("newsletter delivery missing")
	}
	response, err = client.Get(strings.TrimRight(apiAddress, "/") + "/api/v1/message/" + url.PathEscape(messageID) + "/raw")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit message status: %d", response.StatusCode)
	}
	message, err := netmail.ReadMessage(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("To") != "recipient@example.test" || !strings.Contains(string(body), "Frozen recipient content") {
		t.Fatal("incorrect recipient or snapshot content")
	}
	link := regexp.MustCompile(`href="([^"]+)"`).FindSubmatch(body)
	if len(link) != 2 {
		t.Fatal("unsubscribe link missing")
	}
	target, err := url.Parse(string(link[1]))
	if err != nil || target.Host != "example.test" || target.Path != "/_tonkago/newsletter/unsubscribe" {
		t.Fatal("invalid unsubscribe link")
	}
	token := target.Query().Get("token")
	if token == placeholder {
		t.Fatal("placeholder was not replaced")
	}
	consents := NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	if ok, err := consents.Unsubscribe(db.Ctx, token); err != nil || !ok {
		t.Fatalf("unsubscribe: %v, %v", ok, err)
	}
}
