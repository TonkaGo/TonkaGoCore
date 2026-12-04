package service_test

// Email documents (ReferenceCMS-style): publish stores the body editables,
// the settings survive and the state is publishable.

import (
	"encoding/json"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestEmailDocumentPublishStoresBody(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	email := mustDocument(t, documents, siteID, userID, nil, "newsletter", core.DocumentTypeEmail)

	settings := core.Document{
		Template:     "",
		Language:     "de",
		EmailSubject: "Newsletter",
		EmailFrom:    "web@example.com",
		EmailTo:      "liste@example.com",
	}
	if _, err := documents.UpdateSettings(t.Context(), adminAccess(), email.ID, settings); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	body, err := json.Marshal(map[string]any{"text": "Hallo Welt"})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	version, err := documents.Publish(t.Context(), adminAccess(), userID, email.ID, []core.DocumentEditable{
		{Name: "body", Type: "textarea", Data: body},
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if version < 1 {
		t.Fatalf("version = %d, want >= 1", version)
	}

	live, err := documents.ListEditablesPublished(t.Context(), email.ID)
	if err != nil {
		t.Fatalf("list editables: %v", err)
	}
	if len(live) != 1 || live[0].Name != "body" {
		t.Fatalf("live editables = %+v, want one body row", live)
	}

	loaded, err := documents.Get(t.Context(), adminAccess(), email.ID)
	if err != nil || loaded == nil {
		t.Fatalf("get: %v", err)
	}
	if !loaded.Published || loaded.EmailSubject != "Newsletter" || loaded.EmailTo != "liste@example.com" {
		t.Fatalf("loaded = published:%v subject:%q to:%q", loaded.Published, loaded.EmailSubject, loaded.EmailTo)
	}
}
