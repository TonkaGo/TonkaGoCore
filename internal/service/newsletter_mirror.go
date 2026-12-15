package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

// Campaign mirror objects: every newsletter send is mirrored as one
// object of the seeded `newsletter_campaign` class (migration 0058)
// so status, email template and the frozen recipient relations are
// managed with the normal object tools, and the bundle UI can link
// from a campaign to its object. Mirroring is best-effort everywhere:
// a missing class or a rights problem must never fail an actual send
// (the queue tables stay the delivery source of truth).

const newsletterCampaignClassKey = "newsletter_campaign"

func campaignMirrorKey(campaignID int64) string {
	return fmt.Sprintf("newsletter-campaign-%d", campaignID)
}

func campaignMirrorPath(campaignID int64) string {
	return "/" + campaignMirrorKey(campaignID)
}

// mirrorCampaignCreate stores the initial mirror object for a started
// campaign (frozen recipient list included).
func mirrorCampaignCreate(ctx context.Context, objects *ObjectService, campaignID int64, document *core.Document, from string, snapshots []store.NewsletterSnapshot) {
	if objects == nil {
		return
	}
	relations := make([]any, 0, len(snapshots))
	for _, snapshot := range snapshots {
		relations = append(relations, map[string]any{"type": core.RelationTargetObject, "id": snapshot.ObjectID})
	}
	data := map[string]any{
		"campaign_id":     campaignID,
		"status":          "running",
		"subject":         document.EmailSubject,
		"sender":          from,
		"email_document":  map[string]any{"type": core.RelationTargetDocument, "id": document.ID},
		"recipients":      relations,
		"recipient_count": int64(len(snapshots)),
		"sent_count":      int64(0),
		"failed_count":    int64(0),
	}
	if _, err := objects.CreateSystemObject(ctx, nil, campaignMirrorKey(campaignID), newsletterCampaignClassKey, data, 0); err != nil {
		slog.Warn("newsletter campaign mirror create failed", "campaign", campaignID, "error", err)
	}
}

// syncCampaignMirror patches status and counters when they changed.
func syncCampaignMirror(ctx context.Context, objects *ObjectService, access core.UserAccess, userID int64, info *store.NewsletterCampaignInfo) {
	if objects == nil || info == nil {
		return
	}
	object, err := objects.GetByPath(ctx, access, campaignMirrorPath(info.ID))
	if err != nil || object == nil {
		return
	}
	var sent, failed int64
	for _, delivery := range info.Deliveries {
		switch delivery.Status {
		case "sent":
			sent++
		case "failed", "unknown":
			failed++
		}
	}
	current := decodeObjectData(object.Data)
	if current["status"] == info.Status && numberFieldValue(current["sent_count"]) == sent && numberFieldValue(current["failed_count"]) == failed {
		return
	}
	patches := map[string]any{
		"status":       info.Status,
		"sent_count":   sent,
		"failed_count": failed,
	}
	if _, err := objects.Patch(ctx, access, userID, object.ID, patches, -1); err != nil {
		slog.Warn("newsletter campaign mirror sync failed", "campaign", info.ID, "error", err)
	}
}

// enrichMirrorID resolves the mirror object id for API responses.
func (s *NewsletterManagement) enrichMirrorID(ctx context.Context, access core.UserAccess, info *store.NewsletterCampaignInfo) {
	if s.objects == nil || info == nil {
		return
	}
	object, err := s.objects.GetByPath(ctx, access, campaignMirrorPath(info.ID))
	if err != nil || object == nil {
		return
	}
	id := object.ID
	info.MirrorObjectID = &id
}

func decodeObjectData(data json.RawMessage) map[string]any {
	decoded := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return decoded
	}
	return decoded
}

func numberFieldValue(raw any) int64 {
	switch typed := raw.(type) {
	case json.Number:
		value, _ := typed.Int64()
		return value
	case float64:
		return int64(typed)
	case int64:
		return typed
	}
	return 0
}
