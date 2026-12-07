package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/store"
)

type newsletterRecipientSource interface {
	Candidates(context.Context, int64, int64, *bool, json.RawMessage) ([]store.NewsletterCandidateObject, []store.NewsletterConfirmedConsent, error)
}

const PermissionNewslettersManage = "newsletters.manage"

type newsletterClassLookup interface {
	Get(context.Context, int64) (*core.ObjectClass, error)
}

type newsletterDocumentLookup interface {
	Get(context.Context, core.UserAccess, int64) (*core.Document, error)
}

type NewsletterRecipientFilter struct {
	DocumentID int64
	ClassID    int64
	EmailField string
	Published  *bool
	Data       json.RawMessage
}

type NewsletterRecipient struct {
	Object    store.NewsletterCandidateObject
	ConsentID int64
	Email     string
}

type NewsletterExcludedObject struct {
	ID     int64
	Path   string
	Reason string
}

type NewsletterDuplicate struct {
	Email   string
	Objects []NewsletterExcludedObject
}

type NewsletterRecipientPreview struct {
	SiteID     int64
	Recipients []NewsletterRecipient
	Excluded   []NewsletterExcludedObject
	Duplicates []NewsletterDuplicate
}

// Fingerprint binds a subsequent start to the exact previewed audience.
func (p NewsletterRecipientPreview) Fingerprint() (string, error) {
	payload, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("encode newsletter preview: %w", err)
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

type NewsletterRecipientSelector struct {
	source    newsletterRecipientSource
	classes   newsletterClassLookup
	documents newsletterDocumentLookup
}

func NewNewsletterRecipientSelector(source newsletterRecipientSource, classes newsletterClassLookup, documents newsletterDocumentLookup) *NewsletterRecipientSelector {
	return &NewsletterRecipientSelector{source: source, classes: classes, documents: documents}
}

// Preview lists only authorized objects, excludes duplicates and never sends mail.
func (s *NewsletterRecipientSelector) Preview(ctx context.Context, access core.UserAccess, filter NewsletterRecipientFilter) (NewsletterRecipientPreview, error) {
	var result NewsletterRecipientPreview
	if s.source == nil || s.classes == nil || s.documents == nil || filter.DocumentID < 1 || filter.ClassID < 1 {
		return result, fmt.Errorf("%w: invalid newsletter selection", core.ErrInvalid)
	}
	if !access.HasPermission(PermissionNewslettersManage) {
		return result, core.ErrForbidden
	}
	document, err := s.documents.Get(ctx, access, filter.DocumentID)
	if err != nil {
		return result, fmt.Errorf("load newsletter document: %w", err)
	}
	if document == nil {
		return result, core.ErrNotFound
	}
	for _, right := range []core.PathRight{core.RightView, core.RightPublish} {
		if err := requireRight(access, core.ElementDocument, document.Path, right); err != nil {
			return result, err
		}
	}
	if document.Type != core.DocumentTypeEmail || !document.Published || document.SiteID < 1 {
		return result, fmt.Errorf("%w: published site email required", core.ErrInvalid)
	}
	result.SiteID = document.SiteID
	class, err := s.classes.Get(ctx, filter.ClassID)
	if err != nil {
		return result, fmt.Errorf("load newsletter class: %w", err)
	}
	if class == nil {
		return result, core.ErrNotFound
	}
	if !access.IsAdmin && len(access.AllowedClasses) > 0 &&
		!containsString(access.AllowedClasses, class.Key) && !containsString(access.AllowedClasses, class.Name) {
		return result, core.ErrForbidden
	}
	definition, err := fields.ParseClassDefinition(decodeWithNumbers(class.Definition))
	if err != nil {
		return result, fmt.Errorf("parse newsletter class: %w", err)
	}
	validEmailField := false
	for _, field := range definition.Fields {
		if field.Name == filter.EmailField && field.FieldType == fields.FieldEmail && !field.Localized {
			validEmailField = true
			break
		}
	}
	if !validEmailField {
		return result, fmt.Errorf("%w: select a non-localized email field", core.ErrInvalid)
	}
	objects, consents, err := s.source.Candidates(ctx, document.SiteID, class.ID, filter.Published, filter.Data)
	if err != nil {
		return result, fmt.Errorf("load newsletter candidates: %w", err)
	}
	confirmed := make(map[string]int64, len(consents))
	for _, consent := range consents {
		confirmed[consent.Email] = consent.ID
	}
	grouped := make(map[string][]store.NewsletterCandidateObject)
	for _, object := range objects {
		if !access.Allows(core.ElementObject, object.Path, core.RightView) || !access.Allows(core.ElementObject, object.Path, core.RightList) {
			continue
		}
		var data map[string]json.RawMessage
		var address string
		if err := json.Unmarshal(object.Data, &data); err != nil || data == nil || json.Unmarshal(data[filter.EmailField], &address) != nil {
			result.Excluded = append(result.Excluded, NewsletterExcludedObject{ID: object.ID, Path: object.Path, Reason: "invalid_email"})
			continue
		}
		address, err = newsletterAddress(address)
		if err != nil {
			result.Excluded = append(result.Excluded, NewsletterExcludedObject{ID: object.ID, Path: object.Path, Reason: "invalid_email"})
			continue
		}
		grouped[address] = append(grouped[address], object)
	}
	addresses := make([]string, 0, len(grouped))
	for address := range grouped {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	for _, address := range addresses {
		matches := grouped[address]
		if len(matches) > 1 {
			duplicate := NewsletterDuplicate{Email: address}
			for _, object := range matches {
				duplicate.Objects = append(duplicate.Objects, NewsletterExcludedObject{ID: object.ID, Path: object.Path, Reason: "duplicate_email"})
			}
			result.Duplicates = append(result.Duplicates, duplicate)
			continue
		}
		object := matches[0]
		consentID := confirmed[address]
		if consentID == 0 {
			result.Excluded = append(result.Excluded, NewsletterExcludedObject{ID: object.ID, Path: object.Path, Reason: "unconfirmed_consent"})
			continue
		}
		result.Recipients = append(result.Recipients, NewsletterRecipient{Object: object, ConsentID: consentID, Email: address})
	}
	return result, nil
}
