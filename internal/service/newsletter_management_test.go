package service

import (
	"context"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

type testNewsletterManagementStore struct {
	campaigns map[int64]*store.NewsletterCampaignInfo
	ids       []int64
	action    string
}

func (s *testNewsletterManagementStore) CampaignIDs(context.Context, int64) ([]int64, error) {
	return s.ids, nil
}

func (s *testNewsletterManagementStore) Campaign(_ context.Context, id int64) (*store.NewsletterCampaignInfo, error) {
	return s.campaigns[id], nil
}

func (s *testNewsletterManagementStore) CampaignSummary(_ context.Context, id int64) (*store.NewsletterCampaignInfo, error) {
	return s.campaigns[id], nil
}

func (s *testNewsletterManagementStore) Pause(context.Context, int64) (bool, error) {
	s.action = "pause"
	return true, nil
}

func (s *testNewsletterManagementStore) Resume(context.Context, int64) (bool, error) {
	s.action = "resume"
	return true, nil
}

func (s *testNewsletterManagementStore) Retry(context.Context, int64) (bool, error) {
	s.action = "retry"
	return true, nil
}

func TestNewsletterManagementAuthorization(t *testing.T) {
	ctx := context.Background()
	documentID, objectID := int64(2), int64(3)
	path, key, name := "/contacts/one", "contact", "Contact"
	delivery := store.NewsletterDeliveryInfo{ID: 4, ObjectID: &objectID, Path: &path, ClassKey: &key, ClassName: &name, Recipient: "person@example.test"}
	campaign := &store.NewsletterCampaignInfo{ID: 1, DocumentID: &documentID, Deliveries: []store.NewsletterDeliveryInfo{delivery}}
	queue := &testNewsletterManagementStore{campaigns: map[int64]*store.NewsletterCampaignInfo{1: campaign}, ids: []int64{1}}
	manager := NewNewsletterManagement(queue, testNewsletterDocument{&core.Document{ID: documentID, Path: "/mail"}})
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionNewslettersManage: true}, AllowedClasses: []string{"contact"}, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/mail", Rights: core.PathRights{View: true, Publish: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/contacts", Rights: core.PathRights{View: true, List: true}},
	}}
	if _, err := manager.Campaign(ctx, access, 1, false); err != nil {
		t.Fatal(err)
	}
	withoutPermission := access
	withoutPermission.GlobalPermissions = nil
	if _, err := manager.Campaign(ctx, withoutPermission, 1, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("missing newsletter permission: %v", err)
	}
	restricted := access
	restricted.AllowedClasses = []string{"other"}
	if _, err := manager.Campaign(ctx, restricted, 1, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("class restriction: %v", err)
	}
	restricted = access
	restricted.Workspaces = access.Workspaces[:1]
	if _, err := manager.Campaign(ctx, restricted, 1, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("object restriction: %v", err)
	}
	campaign.Deliveries[0].ObjectID = nil
	if list, err := manager.List(ctx, access, documentID); err != nil || len(list) != 0 {
		t.Fatalf("deleted object leaked via list: %+v, %v", list, err)
	}
	if _, err := manager.Campaign(ctx, access, 1, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("deleted object: %v", err)
	}
	if _, err := manager.Campaign(ctx, core.UserAccess{IsAdmin: true}, 1, false); err != nil {
		t.Fatalf("administrator cannot view historical campaign: %v", err)
	}
	campaign.Deliveries[0] = delivery
	campaign.DocumentID = nil
	if _, err := manager.Campaign(ctx, access, 1, false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("deleted document: %v", err)
	}
}

func TestNewsletterManagementActions(t *testing.T) {
	ctx := context.Background()
	documentID, objectID := int64(2), int64(3)
	path, key, name := "/contacts/one", "contact", "Contact"
	campaign := &store.NewsletterCampaignInfo{ID: 1, DocumentID: &documentID, Deliveries: []store.NewsletterDeliveryInfo{
		{ID: 4, ObjectID: &objectID, Path: &path, ClassKey: &key, ClassName: &name},
	}}
	queue := &testNewsletterManagementStore{campaigns: map[int64]*store.NewsletterCampaignInfo{1: campaign}}
	manager := NewNewsletterManagement(queue, testNewsletterDocument{&core.Document{ID: documentID, Path: "/mail"}})
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionNewslettersManage: true}, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.PathRights{View: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{View: true, List: true}},
	}}
	if err := manager.Pause(ctx, access, 1); !errors.Is(err, core.ErrForbidden) || queue.action != "" {
		t.Fatalf("pause without publish: %v, %q", err, queue.action)
	}
	access.Workspaces[0].Rights.Publish = true
	if err := manager.Retry(ctx, access, 1, 4, false); !errors.Is(err, core.ErrInvalid) || queue.action != "" {
		t.Fatalf("retry without acknowledgement: %v, %q", err, queue.action)
	}
	if err := manager.Retry(ctx, access, 1, 5, true); !errors.Is(err, core.ErrNotFound) || queue.action != "" {
		t.Fatalf("retry another delivery: %v, %q", err, queue.action)
	}
	if err := manager.Retry(ctx, access, 1, 4, true); err != nil || queue.action != "retry" {
		t.Fatalf("retry: %v, %q", err, queue.action)
	}
	if err := manager.Pause(ctx, access, 1); err != nil || queue.action != "pause" {
		t.Fatalf("pause: %v, %q", err, queue.action)
	}
	if err := manager.Resume(ctx, access, 1); err != nil || queue.action != "resume" {
		t.Fatalf("resume: %v, %q", err, queue.action)
	}
}
