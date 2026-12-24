package bundle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Errors a host call can wrap; test them with errors.Is to choose the
// HTTP status of an admin endpoint.
var (
	ErrForbidden = core.ErrForbidden
	ErrNotFound  = core.ErrNotFound
	ErrConflict  = core.ErrConflict
	ErrInvalid   = core.ErrInvalid
)

// MailStatus describes the mail transport of the host.
type MailStatus struct {
	// Enabled reports whether SMTP is configured.
	Enabled bool
	// From is the default sender.
	From string
	// DebugRedirect lists the addresses every mail goes to instead of
	// its recipients (empty = normal delivery).
	DebugRedirect []string
}

// MailDocument is an e-mail document prepared for sending: the envelope
// of the document and a renderer for its content.
type MailDocument struct {
	ID        int64
	SiteID    int64
	Path      string
	Published bool
	Subject   string
	// From is the sender of the document, or the default sender.
	From    string
	ReplyTo []string
	// Render returns subject and HTML for one recipient. data fills
	// .Data of the template and the {{ name }} placeholders.
	Render func(ctx context.Context, data map[string]any) (subject, html string, err error)
}

// RenderedMail is one finished mail (see MailDocument.Render).
type RenderedMail struct {
	SiteID  int64
	Profile string
	Access  Access
	// DocumentID is the e-mail document shown in the mail log (0 = none).
	DocumentID int64
	From       string
	To         string
	ReplyTo    []string
	Subject    string
	HTML       string
	// ListUnsubscribe is the address behind the unsubscribe button of
	// mail programs (List-Unsubscribe, RFC 8058). It must accept a POST
	// with the body "List-Unsubscribe=One-Click".
	ListUnsubscribe string
	// Data are the parameters shown in the mail log (optional). Secrets
	// and one-time links are masked there.
	Data map[string]any
}

// MailHost is an optional host extension (type assertion on the host)
// for bundles that send mail to many recipients: they render every mail
// first and send it later. Transport, debug redirect and mail log stay
// in the core. Host.SendMail remains the simple way to send one
// document. An outcome that is not known (*site.DeliveryUnknown) must
// not be retried automatically.
type MailHost interface {
	MailStatus(ctx context.Context) (MailStatus, error)
	// MailDocument loads an e-mail document with the view right of
	// access (nil, nil when the id is unknown or no e-mail document).
	MailDocument(ctx context.Context, access Access, id int64) (*MailDocument, error)
	SendRenderedMail(ctx context.Context, message RenderedMail) (site.EmailReceipt, error)
}

// SiteInfo is the public shape of a site.
type SiteInfo struct {
	ID      int64
	Key     string
	Name    string
	Domains []string
	// BaseURL is scheme and main domain without a trailing slash, for
	// links in mails ("" when the site has no domain).
	BaseURL string
}

// SiteHost is an optional host extension: sites by id (nil, nil when
// unknown).
type SiteHost interface {
	Site(ctx context.Context, id int64) (*SiteInfo, error)
}

// DocumentURLHost is an optional host extension: the public address of a
// page the access may view. Absolute addresses use the main domain of its
// site; without a domain the answer is the path. "" when unknown.
type DocumentURLHost interface {
	DocumentURL(ctx context.Context, access Access, id int64, absolute bool) (string, error)
}

// ClassField is one field of an object class.
type ClassField struct {
	Name      string
	Title     string
	Type      string
	Localized bool
	Required  bool
	// Locked fields cannot be changed by an import or in the studio.
	Locked bool
	// Options are the choices of a select field, in their order.
	Options []ClassOption
}

// ClassOption is one choice of a select field.
type ClassOption struct {
	Value string
	Label string
}

// ClassDetail is an object class with its fields.
type ClassDetail struct {
	ID     int64
	Key    string
	Name   string
	Fields []ClassField
	// AllowInheritance tells that an object created below an object of the
	// same class inherits its values.
	AllowInheritance bool
}

// ObjectQuery selects objects for EachObject; empty fields do not
// filter.
type ObjectQuery struct {
	IDs       []int64
	ClassID   int64
	Published *bool
	// Data is a JSON object the object data must contain.
	Data json.RawMessage
	// WithoutData skips loading the object data (existence checks).
	WithoutData bool
	// Inherited adds the values that a variant takes from its parents to
	// Data. It needs Published true and uses published values only. A
	// variant is left out when the access may not view every parent it
	// inherits from or when one of them is not published. The Data filter
	// still compares only what the object stores itself.
	Inherited bool
}

// ObjectQueryHost is an optional host extension to walk many objects
// without paging.
type ObjectQueryHost interface {
	// ClassDetail returns a class the access may use (nil, nil when the
	// id is unknown, ErrForbidden outside the class whitelist).
	ClassDetail(ctx context.Context, access Access, id int64) (*ClassDetail, error)
	// EachObject calls visit for every matching object the access may
	// list and view, ordered by id, until visit returns false. Numbers in
	// Data are json.Number; password fields are removed.
	EachObject(ctx context.Context, access Access, query ObjectQuery, visit func(Object) bool) error
}

// ObjectImport is one row of an import. ID updates that object, otherwise
// Key is created below ParentPath ("" is the root). Data holds only the
// fields to set; a localized field takes {"de": "…"} and keeps its other
// languages. Files and objects can be given by path ("/products/a.jpg").
type ObjectImport struct {
	ClassKey   string
	ID         int64
	ParentPath string
	Key        string
	Data       map[string]any
	Publish    bool
}

// ObjectImportResult tells what a row did or would do.
type ObjectImportResult struct {
	ID      int64
	Path    string
	Action  string   // "create", "update" or "unchanged"
	Changed []string // field names
	// Problems holds the error codes per field of a refused row.
	Problems map[string][]string
}

// ObjectImportHost is an optional host extension for bulk imports.
type ObjectImportHost interface {
	// ObjectID returns the id of the object at path, 0 when there is none
	// or the access may not view it.
	ObjectID(ctx context.Context, access Access, path string) (int64, error)
	// ImportObject checks a row with the rights of the user, including the
	// publish rules when Publish is set, and then writes it. With dryRun
	// nothing is written and no hook runs. Locked fields cannot be changed
	// and SystemAccess is refused: an import acts for a person.
	ImportObject(ctx context.Context, access Access, row ObjectImport, dryRun bool) (ObjectImportResult, error)
}

// ObjectState is the saved state of an object, which can be newer than the
// published one. Data holds the values with the inherited ones, Own only
// what the object stores itself. Numbers are json.Number, password fields
// are removed.
type ObjectState struct {
	Object
	// Inherits tells that missing values come from the parent object.
	Inherits bool
	// Locked objects are write-protected.
	Locked bool
	Own    map[string]any
}

// ObjectStateHost is an optional host extension for editors that work
// with drafts and with objects that inherit values (variants).
type ObjectStateHost interface {
	// ObjectState returns nil when the object is missing, is a folder or
	// the access may not view it.
	ObjectState(ctx context.Context, access Access, id int64) (*ObjectState, error)
	// ChildStates returns the direct children of an object that the
	// access may list and view, in tree order without folders.
	ChildStates(ctx context.Context, access Access, id int64) ([]ObjectState, error)
}

// RateLimitHost is an optional host extension that protects public
// routes with the form rate limit of the site (TONKAGO_FORM_RATE_*).
type RateLimitHost interface {
	// AllowClient counts one request of the client address. A positive
	// duration means the limit is reached; it is the time to wait.
	AllowClient(r *http.Request) (time.Duration, error)
}

// ClientAddressHost is an optional host extension for public routes that
// limit or check visitors by address. Behind a reverse proxy r.RemoteAddr is
// the proxy, the same for every visitor.
type ClientAddressHost interface {
	// ClientAddress returns the address of the visitor. X-Forwarded-For
	// counts only from the proxies in TONKAGO_TRUSTED_PROXIES. An error
	// means the address is unknown: refuse what depends on it.
	ClientAddress(r *http.Request) (netip.Addr, error)
}

// NewsletterProvider is an optional Bundle extension point: the bundle
// that manages newsletter subscriptions supplies the subscriber that
// page forms and brick forms receive as c.Newsletter. Without such a
// bundle c.Newsletter is nil. The first registered provider wins.
type NewsletterProvider interface {
	NewsletterSubscriber(siteID int64) site.NewsletterSubscriber
}

// AssetCheckBatchSize limits one availability request.
const AssetCheckBatchSize = 100

// AssetCheckHost optionally checks references without returning file details.
// Check map membership: true means readable, false means missing, an
// absent key means unknown (for example, view permission denied).
type AssetCheckHost interface {
	AssetAvailability(context.Context, Access, []int64) (map[int64]bool, error)
}

// MailProfileHost resolves authorized profile names without exposing credentials.
type MailProfileHost interface {
	MailProfiles(ctx context.Context, access Access, siteID int64) ([]string, error)
	MailProfile(ctx context.Context, access Access, siteID int64, requested string) (string, error)
	UserAccess(ctx context.Context, userID int64) (Access, error)
}

// CaptchaSettings is the CAPTCHA of site forms.
type CaptchaSettings struct {
	// Provider is "", "recaptcha-v3", "recaptcha-v2", "turnstile" or
	// "hcaptcha". Empty switches the CAPTCHA off.
	Provider string
	SiteKey  string
	// Secret is only read when saving. Empty keeps the stored key of the
	// same provider. The host never returns it.
	Secret    string
	SecretSet bool
	// MinScore is the threshold of reCAPTCHA v3 (0 = 0.5).
	MinScore float64
	// Fixed tells that TONKAGO_CAPTCHA_* is set. Saving is not possible.
	Fixed bool
}

// CaptchaError names the invalid value: provider, site_key, secret or
// min_score. It is an ErrInvalid.
type CaptchaError struct{ Field string }

func (e *CaptchaError) Error() string { return "captcha: invalid " + e.Field }
func (e *CaptchaError) Unwrap() error { return ErrInvalid }

// CaptchaHost is an optional host extension for the CAPTCHA settings.
type CaptchaHost interface {
	// Captcha needs a signed-in user.
	Captcha(ctx context.Context, access Access) (CaptchaSettings, error)
	// SaveCaptcha needs settings.manage. An invalid value gives a
	// *CaptchaError, also a secret key that the provider refuses.
	SaveCaptcha(ctx context.Context, access Access, settings CaptchaSettings) error
}
