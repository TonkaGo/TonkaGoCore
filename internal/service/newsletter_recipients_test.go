package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

type testNewsletterRecipientSource struct {
	objects  []store.NewsletterCandidateObject
	consents []store.NewsletterConfirmedConsent
	err      error
	siteID   int64
	classID  int64
}

func (s *testNewsletterRecipientSource) Candidates(_ context.Context, siteID, classID int64, _ *bool, _ json.RawMessage) ([]store.NewsletterCandidateObject, []store.NewsletterConfirmedConsent, error) {
	s.siteID, s.classID = siteID, classID
	return s.objects, s.consents, s.err
}

type testNewsletterClass struct{ class *core.ObjectClass }

func (s testNewsletterClass) Get(context.Context, int64) (*core.ObjectClass, error) {
	return s.class, nil
}

type testNewsletterDocument struct{ document *core.Document }

func (s testNewsletterDocument) Get(context.Context, core.UserAccess, int64) (*core.Document, error) {
	return s.document, nil
}

func TestNewsletterRecipientPreview(t *testing.T) {
	source := &testNewsletterRecipientSource{
		objects: []store.NewsletterCandidateObject{
			{ID: 1, Path: "/one", Data: json.RawMessage(`{"email":"one@EXAMPLE.test"}`)},
			{ID: 2, Path: "/two", Data: json.RawMessage(`{"email":"duplicate@example.test"}`)},
			{ID: 3, Path: "/three", Data: json.RawMessage(`{"email":"duplicate@example.test"}`)},
			{ID: 4, Path: "/invalid", Data: json.RawMessage(`{"email":"bad address"}`)},
			{ID: 5, Path: "/unconfirmed", Data: json.RawMessage(`{"email":"other@example.test"}`)},
			{ID: 6, Path: "/private/hidden", Data: json.RawMessage(`{"email":"private@example.test"}`)},
		},
		consents: []store.NewsletterConfirmedConsent{
			{ID: 10, Email: "one@example.test"},
			{ID: 11, Email: "duplicate@example.test"},
			{ID: 12, Email: "private@example.test"},
		},
	}
	class := &core.ObjectClass{ID: 42, Key: "contact", Name: "Contact", Definition: json.RawMessage(`{"fields":[{"name":"email","type":"email"}]}`)}
	document := &core.Document{ID: 7, SiteID: 2, Path: "/newsletter", Type: core.DocumentTypeEmail, Published: true}
	selector := NewNewsletterRecipientSelector(source, testNewsletterClass{class}, testNewsletterDocument{document})
	access := core.UserAccess{AllowedClasses: []string{"contact"}, GlobalPermissions: map[string]bool{PermissionNewslettersManage: true}, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.PathRights{View: true, Publish: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/private", Rights: core.PathRights{}},
	}}
	filter := NewsletterRecipientFilter{DocumentID: 7, ClassID: 42, EmailField: "email", Data: json.RawMessage(`{}`)}
	result, err := selector.Preview(context.Background(), access, filter)
	if err != nil {
		t.Fatal(err)
	}
	if source.siteID != 2 || source.classID != 42 || len(result.Recipients) != 1 ||
		result.Recipients[0].Object.ID != 1 || result.Recipients[0].Email != "one@example.test" ||
		result.Recipients[0].ConsentID != 10 {
		t.Fatalf("unexpected recipients: %+v", result.Recipients)
	}
	if len(result.Duplicates) != 1 || result.Duplicates[0].Email != "duplicate@example.test" ||
		len(result.Duplicates[0].Objects) != 2 || len(result.Excluded) != 2 {
		t.Fatalf("unexpected exclusions: %+v", result)
	}
	if result.Excluded[0].Reason != "invalid_email" || result.Excluded[1].Reason != "unconfirmed_consent" {
		t.Fatalf("exclusion reasons: %+v", result.Excluded)
	}

	delete(access.GlobalPermissions, PermissionNewslettersManage)
	if _, err := selector.Preview(context.Background(), access, filter); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("newsletter permission: %v", err)
	}
	access.GlobalPermissions[PermissionNewslettersManage] = true
	access.AllowedClasses = []string{"other"}
	if _, err := selector.Preview(context.Background(), access, filter); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("class restriction: %v", err)
	}
	access.IsAdmin = true
	filter.EmailField = "missing"
	if _, err := selector.Preview(context.Background(), access, filter); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid email field: %v", err)
	}
	filter.EmailField = "email"
	source.err = errors.New("database unavailable")
	if _, err := selector.Preview(context.Background(), access, filter); !errors.Is(err, source.err) {
		t.Fatalf("database error: %v", err)
	}
}

func TestNewsletterRecipientPreviewRequiresDocumentRights(t *testing.T) {
	source := &testNewsletterRecipientSource{}
	class := &core.ObjectClass{ID: 1, Definition: json.RawMessage(`{"fields":[{"name":"email","type":"email"}]}`)}
	document := &core.Document{ID: 1, SiteID: 1, Path: "/email", Type: core.DocumentTypeEmail, Published: true}
	selector := NewNewsletterRecipientSelector(source, testNewsletterClass{class}, testNewsletterDocument{document})
	filter := NewsletterRecipientFilter{DocumentID: 1, ClassID: 1, EmailField: "email", Data: json.RawMessage(`{}`)}
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionNewslettersManage: true}}
	if _, err := selector.Preview(context.Background(), access, filter); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("document rights: %v", err)
	}
}
