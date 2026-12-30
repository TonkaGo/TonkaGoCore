package bundlehost

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Optional host extensions for bundles that send mail to many
// recipients (bundle/hosts.go): transport and log stay in the core,
// recipients, queue and timing belong to the bundle.

var (
	_ bundle.MailHost          = (*Host)(nil)
	_ bundle.ClientAddressHost = (*Host)(nil)
	_ bundle.SiteHost          = (*Host)(nil)
	_ bundle.ObjectQueryHost   = (*Host)(nil)
	_ bundle.RateLimitHost     = (*Host)(nil)
)

// MailStatus implements bundle.MailHost.
func (h *Host) MailStatus(ctx context.Context) (bundle.MailStatus, error) {
	if h.mails == nil {
		return bundle.MailStatus{}, nil
	}
	redirect, err := h.mails.DebugRedirect(ctx)
	if err != nil {
		return bundle.MailStatus{}, err
	}
	return bundle.MailStatus{Enabled: h.mails.Enabled(), From: h.mails.DefaultFrom(), DebugRedirect: redirect}, nil
}

// MailDocument implements bundle.MailHost.
func (h *Host) MailDocument(ctx context.Context, access bundle.Access, id int64) (*bundle.MailDocument, error) {
	if h.mails == nil || h.documents == nil {
		return nil, core.ErrNotFound
	}
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	document, err := h.documents.Get(ctx, h.toCoreAccess(access), id)
	if err != nil || document == nil || document.Type != core.DocumentTypeEmail {
		return nil, err
	}
	prepared, err := h.mails.Prepare(ctx, document)
	if err != nil {
		return nil, err
	}
	// The profile of the mail follows the website the document is on.
	siteID := document.SiteID
	if website, err := h.documents.SiteOfDocument(ctx, document); err != nil {
		return nil, err
	} else if website != nil {
		siteID = website.ID
	}
	return &bundle.MailDocument{
		ID: document.ID, SiteID: siteID, Path: document.Path, Published: document.Published,
		Subject: document.EmailSubject, From: prepared.From, ReplyTo: prepared.ReplyTo, Render: prepared.Render,
	}, nil
}

// SendRenderedMail implements bundle.MailHost.
func (h *Host) SendRenderedMail(ctx context.Context, message bundle.RenderedMail) (site.EmailReceipt, error) {
	if h.mails == nil {
		return site.EmailReceipt{}, fmt.Errorf("%w: mail is unavailable", core.ErrInvalid)
	}
	var actor *core.UserAccess
	if message.Access.Valid() {
		user := h.toCoreAccess(message.Access)
		actor = &user
	} else if len(h.mails.ProfileNames()) > 0 {
		return site.EmailReceipt{}, bundle.ErrNoAccess
	}
	entry, err := h.mails.SendRendered(ctx, service.RenderedMail{
		SiteID: message.SiteID, Profile: message.Profile, Access: actor,
		DocumentID: message.DocumentID, From: message.From, To: message.To, ReplyTo: message.ReplyTo,
		Subject: message.Subject, HTML: message.HTML, ListUnsubscribe: message.ListUnsubscribe, Data: message.Data,
	})
	// The log entry exists for failed sends too.
	receipt := site.EmailReceipt{LogID: entry.ID}
	var unknown *mail.DeliveryUnknown
	if errors.As(err, &unknown) {
		return receipt, &site.DeliveryUnknown{Err: err}
	}
	return receipt, err
}

// Site implements bundle.SiteHost.
func (h *Host) Site(ctx context.Context, id int64) (*bundle.SiteInfo, error) {
	if h.urls == nil {
		return nil, core.ErrNotFound
	}
	found, err := h.urls.SiteOf(ctx, id)
	if err != nil || found == nil {
		return nil, err
	}
	return &bundle.SiteInfo{
		ID: found.ID, Key: found.Key, Name: found.Name, Domains: slices.Clone(found.Domains),
		BaseURL: h.urls.Base(found),
	}, nil
}

// DocumentURL implements bundle.DocumentURLHost.
func (h *Host) DocumentURL(ctx context.Context, access bundle.Access, id int64, absolute bool) (string, error) {
	if h.urls == nil {
		return "", core.ErrNotFound
	}
	document, err := h.GetDocument(ctx, access, id)
	if err != nil || document == nil {
		return "", err
	}
	return h.urls.Document(ctx, id, absolute)
}

// ClassDetail implements bundle.ObjectQueryHost.
func (h *Host) ClassDetail(ctx context.Context, access bundle.Access, id int64) (*bundle.ClassDetail, error) {
	class, err := h.classes.Get(ctx, id)
	if err != nil || class == nil {
		return nil, err
	}
	coreAccess := h.toCoreAccess(access)
	if !access.Valid() || !classAllowed(coreAccess, class) {
		return nil, core.ErrForbidden
	}
	definition, err := service.ParsedDefinition(*class)
	if err != nil {
		return nil, err
	}
	detail := &bundle.ClassDetail{ID: class.ID, Key: class.Key, Name: class.Name, AllowInheritance: definition.AllowInheritance}
	for _, field := range definition.Fields {
		detail.Fields = append(detail.Fields, bundle.ClassField{
			Name: field.Name, Title: field.Title, Type: string(field.FieldType), Localized: field.Localized, Required: field.Required,
			Locked: field.StudioLocked(), Options: h.fieldOptions(ctx, coreAccess, field),
		})
	}
	return detail, nil
}

// fieldOptions lists the choices of a select field with their labels. A list
// that is filled from objects holds only those that the user may view.
func (h *Host) fieldOptions(ctx context.Context, access core.UserAccess, field fields.FieldDefinition) []bundle.ClassOption {
	var options []bundle.ClassOption
	if field.OptionsProvider == "" {
		for _, value := range field.Options {
			options = append(options, bundle.ClassOption{Value: value, Label: value})
		}
		return options
	}
	if h.options == nil {
		return nil
	}
	entries, err := h.options.ResolvedOptions(ctx, access, field.OptionsProvider)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		options = append(options, bundle.ClassOption{Value: entry.Value, Label: cmp.Or(entry.Label, entry.Value)})
	}
	return options
}

// classAllowed applies the class whitelist of a role (key or name).
func classAllowed(access core.UserAccess, class *core.ObjectClass) bool {
	return access.IsAdmin || len(access.AllowedClasses) == 0 ||
		slices.Contains(access.AllowedClasses, class.Key) || slices.Contains(access.AllowedClasses, class.Name)
}

// objectQueryPage is the page size of EachObject.
const objectQueryPage = 500

// EachObject implements bundle.ObjectQueryHost.
func (h *Host) EachObject(ctx context.Context, access bundle.Access, query bundle.ObjectQuery, visit func(bundle.Object) bool) error {
	if h.objectQuery == nil {
		return core.ErrNotFound
	}
	if !access.Valid() {
		return bundle.ErrNoAccess
	}
	if len(query.Data) > 0 {
		var filter map[string]json.RawMessage
		if json.Unmarshal(query.Data, &filter) != nil || filter == nil {
			return fmt.Errorf("%w: object filter must be a JSON object", core.ErrInvalid)
		}
	}
	if query.Inherited && (query.Published == nil || !*query.Published) {
		return fmt.Errorf("%w: inherited values need the published filter", core.ErrInvalid)
	}
	coreAccess := h.toCoreAccess(access)
	classes := map[int64]*core.ObjectClass{}
	for after := int64(0); ; {
		rows, err := h.objectQuery.Page(ctx, store.ObjectQueryFilter{
			IDs: query.IDs, ClassID: query.ClassID, Published: query.Published, Data: query.Data,
			WithoutData: query.WithoutData, After: after, Limit: objectQueryPage,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			after = row.ID
			class, known := classes[row.ClassID]
			if !known {
				if class, err = h.classes.Get(ctx, row.ClassID); err != nil {
					return err
				}
				classes[row.ClassID] = class
			}
			if class == nil || !classAllowed(coreAccess, class) ||
				!coreAccess.Allows(core.ElementObject, row.Path, core.RightList) ||
				!coreAccess.Allows(core.ElementObject, row.Path, core.RightView) {
				continue
			}
			object := bundle.Object{ID: row.ID, Key: row.Key, Path: row.Path, ClassKey: class.Key, Published: row.Published}
			if !query.WithoutData {
				if query.Inherited && row.Inherits {
					object.Data, err = h.objects.PublishedInheritedData(ctx, coreAccess, row.ID)
					if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrConflict) {
						continue
					}
					if err != nil {
						return fmt.Errorf("object %d inherited data: %w", row.ID, err)
					}
				} else {
					decoder := json.NewDecoder(bytes.NewReader(row.Data))
					decoder.UseNumber()
					if err := decoder.Decode(&object.Data); err != nil {
						return fmt.Errorf("object %d data: %w", row.ID, err)
					}
				}
				if err := h.objects.RedactPasswordFields(ctx, class.Key, object.Data); err != nil {
					return err
				}
			}
			if !visit(object) {
				return nil
			}
		}
		if len(rows) < objectQueryPage {
			return nil
		}
	}
}

// AllowClient implements bundle.RateLimitHost.
func (h *Host) AllowClient(r *http.Request) (time.Duration, error) {
	if h.allowClient == nil {
		return 0, fmt.Errorf("rate limit is unavailable")
	}
	return h.allowClient(r)
}

// ClientAddress implements bundle.ClientAddressHost.
func (h *Host) ClientAddress(r *http.Request) (netip.Addr, error) {
	if h.clientAddress == nil {
		return netip.Addr{}, fmt.Errorf("client address is unavailable")
	}
	return h.clientAddress(r)
}

func (h *Host) MailProfiles(ctx context.Context, access bundle.Access, id int64) ([]string, error) {
	if !access.Valid() || h.mails == nil {
		return nil, bundle.ErrNoAccess
	}
	return h.mails.ProfileChoices(ctx, id, h.toCoreAccess(access))
}
func (h *Host) MailProfile(ctx context.Context, access bundle.Access, id int64, requested string) (string, error) {
	if !access.Valid() {
		return "", bundle.ErrNoAccess
	}
	user := h.toCoreAccess(access)
	return h.mails.ResolveProfile(ctx, id, requested, &user)
}
