package admin_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

func TestNewsletterAPIProtectsPreviewAndCampaignHistory(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser(db.Ctx, "editor", "editor@example.test", "Korrekt-Pferd-42-Batterie!", "Editor", false); err != nil {
		t.Fatal(err)
	}
	var documentID, classID, objectID, consentID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'newsletter-api', '/newsletter-api', 'email', true) RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('newsletter_contacts', 'NewsletterContacts', '{"fields":[{"name":"email","type":"email"}]}') RETURNING id`).Scan(&classID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO objects (key, path, type, class_id, data)
		VALUES ('newsletter-contact', '/newsletter-contact', 'object', $1, '{"email":"person@example.test"}') RETURNING id`, classID).Scan(&objectID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at)
		VALUES (1, 'person@example.test', 'confirmed', 'Updates', now()) RETURNING id`).Scan(&consentID); err != nil {
		t.Fatal(err)
	}
	queue := store.NewNewsletterQueue(db.Pool, db.Queries())
	placeholder := strings.Repeat("a", 43)
	campaignID, err := queue.Create(db.Ctx, 1, documentID, nil, []store.NewsletterSnapshot{{
		ConsentID: consentID, ObjectID: objectID, Recipient: "person@example.test", Sender: "sender@example.test",
		HTMLBody:               `<a href="https://example.test/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`,
		UnsubscribePlaceholder: placeholder,
	}})
	if err != nil {
		t.Fatal(err)
	}
	state.NewsletterSelector = service.NewNewsletterRecipientSelector(
		store.NewNewsletterRecipientSource(db.Pool, db.Queries()), store.NewObjectClasses(db.Queries()), state.Documents)
	state.NewsletterManagement = service.NewNewsletterManagement(queue, state.Documents)
	documentPath := fmt.Sprintf("/admin/api/v1/documents/%d/newsletters", documentID)
	campaignPath := fmt.Sprintf("/admin/api/v1/newsletters/%d", campaignID)
	if code, _ := apiRequest(t, handler, "", http.MethodGet, campaignPath, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous campaign = %d", code)
	}
	editorCookie, editorToken := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	if code, _ := apiRequest(t, handler, editorCookie, http.MethodGet, campaignPath, "", nil); code != http.StatusForbidden {
		t.Fatalf("unauthorized campaign = %d", code)
	}
	selection := map[string]any{"class_id": classID, "email_field": "email", "data": map[string]any{}}
	if code, _ := apiRequest(t, handler, editorCookie, http.MethodPost, documentPath+"/preview", editorToken, selection); code != http.StatusForbidden {
		t.Fatalf("unauthorized preview = %d", code)
	}
	cookie, token := loggedInAPISession(t, handler)
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, documentPath+"/preview", "", selection); code != http.StatusForbidden {
		t.Fatalf("preview without CSRF = %d", code)
	}
	code, body := apiRequest(t, handler, cookie, http.MethodPost, documentPath+"/preview", token, selection)
	if code != http.StatusOK {
		t.Fatalf("preview = %d, %v", code, body)
	}
	preview := apiMap(t, body)
	recipients, ok := preview["recipients"].([]any)
	if !ok || len(recipients) != 1 || preview["fingerprint"] == "" || apiMap(t, recipients[0])["email"] != "person@example.test" {
		t.Fatalf("preview = %v", body)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, documentPath, token, selection); code != http.StatusNotImplemented {
		t.Fatalf("unwired start = %d", code)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE sites SET domains = ARRAY['example.test'] WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	sender := &testEmailSender{}
	mails := service.NewMailService(service.Config{SMTPHost: "fake", SMTPFrom: "sender@example.test"}, sender, store.NewEmailLogs(db.Queries()),
		func(_ context.Context, _ *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
			return `<a href="` + html.EscapeString(data["UnsubscribeURL"].(string)) + `">Unsubscribe</a>`, nil
		}, state.Documents)
	state.NewsletterCampaigns = service.NewNewsletterCampaignService(
		state.NewsletterSelector, mails, store.NewDocuments(db.Pool, db.Queries()), queue)
	selection["fingerprint"] = "stale"
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, documentPath, token, selection); code != http.StatusConflict {
		t.Fatalf("stale fingerprint = %d", code)
	}
	selection["fingerprint"] = preview["fingerprint"]
	if code, body := apiRequest(t, handler, cookie, http.MethodPost, documentPath, token, selection); code != http.StatusCreated {
		t.Fatalf("start = %d, %v", code, body)
	}
	if len(sender.messages) != 0 {
		t.Fatal("starting a campaign sent mail without a worker")
	}
	code, body = apiRequest(t, handler, cookie, http.MethodGet, documentPath, "", nil)
	if code != http.StatusOK || len(body.([]any)) != 2 {
		t.Fatalf("list = %d, %v", code, body)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, campaignPath+"/pause", "", nil); code != http.StatusForbidden {
		t.Fatalf("pause without CSRF = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, campaignPath+"/pause", token, nil); code != http.StatusOK {
		t.Fatalf("pause = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, campaignPath+"/resume", token, nil); code != http.StatusOK {
		t.Fatalf("resume = %d", code)
	}
	delivery, err := queue.Claim(db.Ctx, 60, 120)
	if err != nil || delivery == nil {
		t.Fatalf("claim = %+v, %v", delivery, err)
	}
	if err := queue.Finish(db.Ctx, delivery.ID, delivery.Token, "unknown", nil, "test interruption"); err != nil {
		t.Fatal(err)
	}
	retryPath := fmt.Sprintf("%s/deliveries/%d/retry", campaignPath, delivery.ID)
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, retryPath, token, map[string]any{}); code != http.StatusBadRequest {
		t.Fatalf("unacknowledged retry = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, retryPath, token, map[string]any{"acknowledge_duplicate": true}); code != http.StatusOK {
		t.Fatalf("acknowledged retry = %d", code)
	}
}
