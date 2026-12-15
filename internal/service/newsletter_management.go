package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

type newsletterManagementStore interface {
	CampaignIDs(context.Context, int64) ([]int64, error)
	Campaign(context.Context, int64) (*store.NewsletterCampaignInfo, error)
	CampaignSummary(context.Context, int64) (*store.NewsletterCampaignInfo, error)
	Pause(context.Context, int64) (bool, error)
	Resume(context.Context, int64) (bool, error)
	Retry(context.Context, int64) (bool, error)
}

type NewsletterManagement struct {
	queue     newsletterManagementStore
	documents newsletterDocumentLookup
	objects   *ObjectService
}

func NewNewsletterManagement(queue newsletterManagementStore, documents newsletterDocumentLookup) *NewsletterManagement {
	return &NewsletterManagement{queue: queue, documents: documents}
}

// SetObjects enables campaign mirror objects (newsletter_campaign
// class) and mirror id enrichment; nil keeps mirroring disabled.
func (s *NewsletterManagement) SetObjects(objects *ObjectService) {
	s.objects = objects
}

// Campaign authorizes every recipient before returning any campaign details.
// Deleted documents or recipients are visible only to administrators.
func (s *NewsletterManagement) Campaign(ctx context.Context, access core.UserAccess, id int64, modify bool) (*store.NewsletterCampaignInfo, error) {
	return s.campaign(ctx, access, id, modify, false)
}

// campaignSummary is the list-view variant without attempt history.
func (s *NewsletterManagement) campaignSummary(ctx context.Context, access core.UserAccess, id int64) (*store.NewsletterCampaignInfo, error) {
	return s.campaign(ctx, access, id, false, true)
}

func (s *NewsletterManagement) campaign(ctx context.Context, access core.UserAccess, id int64, modify bool, summary bool) (*store.NewsletterCampaignInfo, error) {
	if !access.HasPermission(PermissionNewslettersManage) {
		return nil, core.ErrForbidden
	}
	if s.queue == nil || s.documents == nil || id < 1 {
		return nil, fmt.Errorf("%w: invalid newsletter campaign", core.ErrInvalid)
	}
	loader := s.queue.Campaign
	if summary {
		loader = s.queue.CampaignSummary
	}
	campaign, err := loader(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load newsletter campaign: %w", err)
	}
	if campaign == nil {
		return nil, core.ErrNotFound
	}
	if access.IsAdmin {
		s.enrichMirrorID(ctx, access, campaign)
		syncCampaignMirror(ctx, s.objects, access, access.UserID, campaign)
		return campaign, nil
	}
	if campaign.DocumentID == nil || len(campaign.Deliveries) == 0 {
		return nil, core.ErrForbidden
	}
	document, err := s.documents.Get(ctx, access, *campaign.DocumentID)
	if err != nil {
		return nil, fmt.Errorf("load newsletter document: %w", err)
	}
	if document == nil {
		return nil, core.ErrForbidden
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	if modify {
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
			return nil, err
		}
	}
	for _, delivery := range campaign.Deliveries {
		if delivery.ObjectID == nil || delivery.Path == nil || delivery.ClassKey == nil || delivery.ClassName == nil {
			return nil, core.ErrForbidden
		}
		if len(access.AllowedClasses) > 0 &&
			!containsString(access.AllowedClasses, *delivery.ClassKey) && !containsString(access.AllowedClasses, *delivery.ClassName) {
			return nil, core.ErrForbidden
		}
		if !access.Allows(core.ElementObject, *delivery.Path, core.RightList) ||
			!access.Allows(core.ElementObject, *delivery.Path, core.RightView) {
			return nil, core.ErrForbidden
		}
	}
	return campaign, nil
}

func (s *NewsletterManagement) List(ctx context.Context, access core.UserAccess, documentID int64) ([]store.NewsletterCampaignInfo, error) {
	if !access.HasPermission(PermissionNewslettersManage) {
		return nil, core.ErrForbidden
	}
	if s.queue == nil || s.documents == nil || documentID < 1 {
		return nil, fmt.Errorf("%w: invalid newsletter document", core.ErrInvalid)
	}
	document, err := s.documents.Get(ctx, access, documentID)
	if err != nil {
		return nil, fmt.Errorf("load newsletter document: %w", err)
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	ids, err := s.queue.CampaignIDs(ctx, documentID)
	if err != nil {
		return nil, fmt.Errorf("list newsletter campaigns: %w", err)
	}
	result := make([]store.NewsletterCampaignInfo, 0, len(ids))
	for _, id := range ids {
		campaign, err := s.campaignSummary(ctx, access, id)
		if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, *campaign)
	}
	return result, nil
}

func (s *NewsletterManagement) Pause(ctx context.Context, access core.UserAccess, id int64) error {
	if _, err := s.Campaign(ctx, access, id, true); err != nil {
		return err
	}
	changed, err := s.queue.Pause(ctx, id)
	if err != nil {
		return fmt.Errorf("pause newsletter campaign: %w", err)
	}
	if !changed {
		return fmt.Errorf("%w: newsletter campaign cannot be paused", core.ErrConflict)
	}
	if _, err := s.campaignSummary(ctx, access, id); err != nil {
		return fmt.Errorf("reload paused campaign: %w", err)
	}
	return nil
}

func (s *NewsletterManagement) Resume(ctx context.Context, access core.UserAccess, id int64) error {
	if _, err := s.Campaign(ctx, access, id, true); err != nil {
		return err
	}
	changed, err := s.queue.Resume(ctx, id)
	if err != nil {
		return fmt.Errorf("resume newsletter campaign: %w", err)
	}
	if !changed {
		return fmt.Errorf("%w: newsletter campaign cannot be resumed", core.ErrConflict)
	}
	if _, err := s.campaignSummary(ctx, access, id); err != nil {
		return fmt.Errorf("reload resumed campaign: %w", err)
	}
	return nil
}

// Retry requires explicit acknowledgement because an unknown attempt may have arrived.
func (s *NewsletterManagement) Retry(ctx context.Context, access core.UserAccess, campaignID, deliveryID int64, acknowledgeDuplicate bool) error {
	campaign, err := s.Campaign(ctx, access, campaignID, true)
	if err != nil {
		return err
	}
	if !acknowledgeDuplicate {
		return fmt.Errorf("%w: duplicate delivery risk must be acknowledged", core.ErrInvalid)
	}
	found := false
	for _, delivery := range campaign.Deliveries {
		if delivery.ID == deliveryID {
			found = true
			break
		}
	}
	if !found {
		return core.ErrNotFound
	}
	changed, err := s.queue.Retry(ctx, deliveryID)
	if err != nil {
		return fmt.Errorf("retry newsletter delivery: %w", err)
	}
	if !changed {
		return fmt.Errorf("%w: newsletter delivery cannot be retried", core.ErrConflict)
	}
	return nil
}
