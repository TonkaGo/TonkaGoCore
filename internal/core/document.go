package core

import (
	"encoding/json"
	"time"
)

// Document types (documents.type).
const (
	DocumentTypeDocument = "document"
	DocumentTypeSnippet  = "snippet"
	DocumentTypeLink     = "link"
	DocumentTypeFolder   = "folder"
	DocumentTypeEmail    = "email"
)

// ValidDocumentType reports whether the type is known.
func ValidDocumentType(value string) bool {
	switch value {
	case DocumentTypeDocument, DocumentTypeSnippet, DocumentTypeLink, DocumentTypeFolder, DocumentTypeEmail:
		return true
	default:
		return false
	}
}

// Document is one node of the document tree of a site.
type Document struct {
	ID       int64
	SiteID   int64
	ParentID *int64
	Key      string
	Path     string
	Type     string
	Template string
	// Controller is the document-level controller key selected in
	// the page settings ("" = the template's own registration).
	Controller string
	// StaticEnabled turns on static page generation for this
	// document; StaticLifetimeMinutes is its freshness window
	// (0 = regenerate only on publish); StaticGeneratedAt stamps
	// the last generation (nil = never).
	StaticEnabled         bool
	StaticLifetimeMinutes int
	StaticGeneratedAt     *time.Time
	Language              string
	TranslationGroupID    *int64
	Published             bool
	Locked                bool
	SortIndex             int
	SeoTitle              string
	SeoDescription        string
	SeoCanonical          string
	SeoRobots             string
	OgImageAssetID        *int64
	NavName               string
	NavTitle              string
	NavHidden             bool
	NavTarget             string
	LinkTarget            string
	// Link documents reference a document or asset by ID (editor-
	// style): the URL is resolved at read time so moves and renames
	// keep working. LinkTarget holds the external target (URL,
	// mailto:).
	LinkDocumentID *int64
	LinkAssetID    *int64
	// Email documents (editor-style) hold the mail envelope in their
	// settings; the editables are the body.
	EmailSubject string
	EmailFrom    string
	EmailTo      string
	EmailReplyTo string
	EmailCc      string
	EmailBcc     string
	// ChildCount is the number of direct children; list queries fill
	// it so the studio can hide the expand arrow for childless nodes.
	ChildCount int
	CreatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// DocumentEditable is one editable of a document (live state).
type DocumentEditable struct {
	Name string
	Type string
	Data json.RawMessage
}

// Site is one configured site (multi-site support).
type Site struct {
	ID              int64
	Key             string
	Name            string
	DefaultLanguage string
	// RootDocumentID is the "Startseite" of the site; the navigation
	// renders from here and the host matching starts below it.
	RootDocumentID *int64
	IsDefault      bool
	Revision       int64
	// Domains are host names assigned to this site (multi-site); the
	// first entry is the main domain (see RedirectToMainDomain). An entry
	// may name a port for links; hosts match without it (DomainHost).
	Domains []string
	// ErrorDocumentID links the 404 page of the site.
	ErrorDocumentID *int64
	// RedirectToMainDomain sends every secondary domain (302) to the
	// main domain (editor-style).
	RedirectToMainDomain bool
	// ErrorDocuments maps a language code to a 404 document id; the
	// selection uses the Accept-Language header.
	ErrorDocuments map[string]int64
	// RedirectUnknownDomains sends requests to hosts that match no
	// site to the main domain of the default site (302, GET/HEAD
	// only). Default off: unknown hosts render the default site home.
	RedirectUnknownDomains bool
	// MailFrom is the default sender of the site's e-mail documents
	// ("" = TONKAGO_SMTP_FROM).
	MailFrom    string
	MailProfile string
}

// NewDocument holds the fields to create a document.
type NewDocument struct {
	SiteID     int64
	ParentID   *int64
	Key        string
	Path       string
	Type       string
	Template   string
	Controller string
	Language   string
	SortIndex  int
	CreatedBy  *int64
	// SeoTitle and NavName seed the document settings at creation
	// (the create dialog asks for title and navigation right away).
	SeoTitle string
	NavName  string
}

// NavEntry is one navigation link rendered by the site layout.
type NavEntry struct {
	URL    string
	Label  string
	Active bool
	// TargetDocumentID identifies internal link targets for site-aware URLs.
	TargetDocumentID *int64
	// Children are the nested subpages (folders render as groups,
	// pages nest their subpages).
	Children []NavEntry
}

// DocumentScan describes the candidate set before workspace and site checks.
type DocumentScan struct {
	Query, Type, Language, PathPrefix string
	ExcludeTypes                      []string
	Published                         *bool
}

// TranslationDocument is a page or snippet in the translation overview.
type TranslationDocument struct {
	ID        int64
	SiteID    int64
	GroupID   *int64
	Path      string
	Type      string
	Language  string
	Published bool
	// Hash is the content that a translation is compared with.
	Hash      string
	ChangedAt time.Time
	// The last confirmation, zero without one.
	CheckedSourceID int64
	CheckedHash     string
	CheckedAt       *time.Time
	CheckedBy       string
}
