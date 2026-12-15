package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterCampaignPersistsAndSendsFrozenContent(t *testing.T) {
	db := dbtest.New(t)
	var documentID, classID, objectID, userID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username, email, password_hash, display_name)
		VALUES ('campaign-admin', 'admin@example.test', 'test-only', 'Admin') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'campaign-email', '/campaign-email', 'email', true) RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('campaign_contacts', 'CampaignContacts', '{"fields":[{"name":"email","type":"email"}]}') RETURNING id`).Scan(&classID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO objects (key, path, type, class_id, data)
		VALUES ('contact', '/contact', 'object', $1, '{"email":"contact@example.test","name":"Original"}') RETURNING id`, classID).Scan(&objectID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at)
		VALUES (1, 'contact@example.test', 'confirmed', 'Updates', now())`); err != nil {
		t.Fatal(err)
	}
	document := &core.Document{ID: documentID, SiteID: 1, Path: "/campaign-email", Type: core.DocumentTypeEmail, Published: true, Template: "site/emails/newsletter.html", EmailFrom: "sender@example.test", EmailSubject: "Original subject"}
	documents := &campaignTestDocuments{document: document}
	selector := NewNewsletterRecipientSelector(store.NewNewsletterRecipientSource(db.Pool, db.Queries()), store.NewObjectClasses(db.Queries()), documents)
	tmpl := template.Must(template.New("newsletter").Parse(`<p>{{.Object.name}}</p><a href="{{.UnsubscribeURL}}">Abmelden</a>`))
	render := func(_ context.Context, _ *core.Document, _ []core.DocumentEditable, _ string, data map[string]any) (string, error) {
		var output bytes.Buffer
		err := tmpl.Execute(&output, data)
		return output.String(), err
	}
	sender := &recordingSender{}
	mails := NewMailService(Config{SMTPHost: "fake"}, sender, store.NewEmailLogs(db.Queries()), render, documents)
	queue := store.NewNewsletterQueue(db.Pool, db.Queries())
	service := NewNewsletterCampaignService(selector, mails, campaignTestSites{&core.Site{ID: 1, Domains: []string{"example.test"}}}, queue)
	filter := NewsletterRecipientFilter{DocumentID: documentID, ClassID: classID, EmailField: "email", Data: json.RawMessage(`{}`)}
	access := core.UserAccess{UserID: userID, IsAdmin: true}
	preview, err := selector.Preview(db.Ctx, access, filter)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := preview.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	campaign, _, err := service.Start(db.Ctx, access, filter, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	manager := NewNewsletterManagement(queue, documents)
	if err := manager.Pause(db.Ctx, access, campaign); err != nil {
		t.Fatalf("pause campaign: %v", err)
	}
	if err := manager.Resume(db.Ctx, access, campaign); err != nil {
		t.Fatalf("resume campaign: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE objects SET data = '{"email":"contact@example.test","name":"Changed"}' WHERE id = $1`, objectID); err != nil {
		t.Fatal(err)
	}
	document.EmailSubject = "Changed subject"
	if processed, err := NewNewsletterWorker(queue, mails).ProcessOne(db.Ctx, 60); err != nil || !processed {
		t.Fatalf("process snapshot: processed=%v error=%v", processed, err)
	}
	if len(sender.messages) != 1 || sender.messages[0].Subject != "Original subject" ||
		!strings.Contains(sender.messages[0].HTMLBody, "<p>Original</p>") ||
		strings.Contains(sender.messages[0].HTMLBody, "Changed") {
		t.Fatalf("frozen message = %+v", sender.messages)
	}
	var status string
	if err := db.Pool.QueryRow(db.Ctx, "SELECT status FROM newsletter_campaigns WHERE id = $1", campaign).Scan(&status); err != nil || status != "completed" {
		t.Fatalf("campaign status = %q, %v", status, err)
	}
	campaigns, err := manager.List(db.Ctx, access, documentID)
	if err != nil || len(campaigns) != 1 || campaigns[0].Status != "completed" ||
		len(campaigns[0].Deliveries) != 1 || campaigns[0].Deliveries[0].Recipient != "contact@example.test" {
		t.Fatalf("campaign history = %+v, %v", campaigns, err)
	}
	detail, err := manager.Campaign(db.Ctx, access, campaign, false)
	if err != nil || len(detail.Deliveries) != 1 || len(detail.Deliveries[0].Attempts) != 1 || detail.Deliveries[0].Attempts[0].Status != "sent" {
		t.Fatalf("campaign detail attempts = %+v, %v", detail, err)
	}
	editor := core.UserAccess{UserID: userID, GlobalPermissions: map[string]bool{PermissionNewslettersManage: true},
		AllowedClasses: []string{"campaign_contacts"}, Workspaces: []core.WorkspaceGrant{
			{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/campaign-email", Rights: core.PathRights{View: true, Publish: true}},
			{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/contact", Rights: core.PathRights{View: true, List: true}},
		}}
	if _, err := manager.Campaign(db.Ctx, editor, campaign, false); err != nil {
		t.Fatalf("authorized editor: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE objects SET path = '/private/contact' WHERE id = $1`, objectID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Campaign(db.Ctx, editor, campaign, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("moved object leaked campaign: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `DELETE FROM objects WHERE id = $1`, objectID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Campaign(db.Ctx, editor, campaign, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("deleted object leaked campaign: %v", err)
	}
	if _, err := manager.Campaign(db.Ctx, access, campaign, false); err != nil {
		t.Fatalf("admin history after deletion: %v", err)
	}
}
