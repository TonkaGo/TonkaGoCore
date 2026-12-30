package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Limits of share links.
const (
	ShareLinkMaxDays     = 90
	shareLinkMaxActive   = 50
	shareLinkMaxLabel    = 120
	shareLinkMinPassword = 8
	shareLinkMaxPassword = 128
)

// ErrShareThrottled refuses a password after too many wrong ones.
var ErrShareThrottled = errors.New("too many share link passwords")

type shareLinkStore interface {
	Create(ctx context.Context, link core.ShareLink, maxActive int) (core.ShareLink, error)
	List(ctx context.Context, documentID, assetID *int64) ([]core.ShareLink, error)
	Get(ctx context.Context, id int64) (*core.ShareLink, error)
	ByToken(ctx context.Context, tokenHash string) (*core.ShareLink, error)
	Touch(ctx context.Context, id int64) error
	Delete(ctx context.Context, id int64) (bool, error)
}

type shareLinkLimiter interface {
	Locked(ctx context.Context, key string) (bool, time.Time, error)
	RecordShareFailure(ctx context.Context, key string) (bool, error)
	Clear(ctx context.Context, key string)
}

// ShareLinkService manages time-limited links to page previews and files.
// A link shows what its creator may see at the time of the request, so it
// ends when the creator loses the right or the account.
type ShareLinkService struct {
	Store     shareLinkStore
	Limiter   shareLinkLimiter
	Documents interface {
		Get(ctx context.Context, access core.UserAccess, id int64) (*core.Document, error)
	}
	Assets interface {
		Get(ctx context.Context, access core.UserAccess, id int64) (*core.Asset, error)
	}
	Users interface {
		FindUser(ctx context.Context, id int64) (*core.User, error)
		Access(ctx context.Context, userID int64) (core.UserAccess, error)
	}
	// Secret signs the addresses of the files inside a shared page.
	Secret string
}

// NewShareLink describes a link to create.
type NewShareLink struct {
	Kind     core.ElementType // core.ElementDocument or core.ElementAsset
	ID       int64
	Label    string
	Password string
	// ExpiresAt is chosen by the user, at most ShareLinkMaxDays ahead.
	ExpiresAt time.Time
}

// authorize requires the publish right: a link makes content available
// outside the account system. It returns the ids for the store.
func (s *ShareLinkService) authorize(ctx context.Context, access core.UserAccess, kind core.ElementType, id int64) (documentID, assetID *int64, err error) {
	switch kind {
	case core.ElementDocument:
		document, err := s.Documents.Get(ctx, access, id)
		if err != nil {
			return nil, nil, err
		}
		if document == nil {
			return nil, nil, core.ErrNotFound
		}
		if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeEmail {
			return nil, nil, fmt.Errorf("%w: Only pages, emails and files can be shared", core.ErrInvalid)
		}
		return &document.ID, nil, requireRight(access, core.ElementDocument, document.Path, core.RightPublish)
	case core.ElementAsset:
		asset, err := s.Assets.Get(ctx, access, id)
		if err != nil {
			return nil, nil, err
		}
		if asset == nil {
			return nil, nil, core.ErrNotFound
		}
		if asset.Type == core.AssetTypeFolder {
			return nil, nil, fmt.Errorf("%w: Only pages, emails and files can be shared", core.ErrInvalid)
		}
		return nil, &asset.ID, requireRight(access, core.ElementAsset, asset.Path, core.RightPublish)
	}
	return nil, nil, core.ErrNotFound
}

// List returns the active links of an element.
func (s *ShareLinkService) List(ctx context.Context, access core.UserAccess, kind core.ElementType, id int64) ([]core.ShareLink, error) {
	documentID, assetID, err := s.authorize(ctx, access, kind, id)
	if err != nil {
		return nil, err
	}
	return s.Store.List(ctx, documentID, assetID)
}

// Create stores a link and returns its token, which is not kept.
func (s *ShareLinkService) Create(ctx context.Context, access core.UserAccess, userID int64, input NewShareLink) (core.ShareLink, string, error) {
	label, now := strings.TrimSpace(input.Label), time.Now()
	// The last day counts completely in every time zone, also when the clock changes.
	latest := now.Add((ShareLinkMaxDays+1)*24*time.Hour + time.Hour)
	switch {
	case !input.ExpiresAt.After(now) || input.ExpiresAt.After(latest):
		return core.ShareLink{}, "", fmt.Errorf("%w: The link must end in the future and within 90 days", core.ErrInvalid)
	case utf8.RuneCountInString(label) > shareLinkMaxLabel || !utf8.ValidString(label):
		return core.ShareLink{}, "", fmt.Errorf("%w: The label is too long", core.ErrInvalid)
	case input.Password != "" && (utf8.RuneCountInString(input.Password) < shareLinkMinPassword || len(input.Password) > shareLinkMaxPassword):
		return core.ShareLink{}, "", fmt.Errorf("%w: The password needs 8 to 128 characters", core.ErrInvalid)
	}
	documentID, assetID, err := s.authorize(ctx, access, input.Kind, input.ID)
	if err != nil {
		return core.ShareLink{}, "", err
	}
	active, err := s.Store.List(ctx, documentID, assetID)
	if err != nil {
		return core.ShareLink{}, "", err
	}
	// Fast path for the friendly message; the cap is also enforced
	// atomically inside the insert below, so parallel creates that pass
	// this check still cannot exceed it.
	if len(active) >= shareLinkMaxActive {
		return core.ShareLink{}, "", fmt.Errorf("%w: There are too many links. Delete one first", core.ErrConflict)
	}
	passwordHash := ""
	if input.Password != "" {
		if passwordHash, err = HashPassword(input.Password); err != nil {
			return core.ShareLink{}, "", err
		}
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return core.ShareLink{}, "", fmt.Errorf("share link token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	link, err := s.Store.Create(ctx, core.ShareLink{
		TokenHash: shareTokenHash(token), DocumentID: documentID, AssetID: assetID, Label: label, PasswordHash: passwordHash,
		CreatedBy: userID, ExpiresAt: input.ExpiresAt,
	}, shareLinkMaxActive)
	return link, token, err
}

// Delete ends a link at once.
func (s *ShareLinkService) Delete(ctx context.Context, access core.UserAccess, id int64) (core.ShareLink, error) {
	link, err := s.Store.Get(ctx, id)
	if err != nil {
		return core.ShareLink{}, err
	}
	if link == nil {
		return core.ShareLink{}, core.ErrNotFound
	}
	kind, elementID := ShareLinkElement(*link)
	if _, _, err := s.authorize(ctx, access, kind, elementID); err != nil {
		return core.ShareLink{}, err
	}
	deleted, err := s.Store.Delete(ctx, id)
	if err == nil && !deleted {
		err = core.ErrNotFound
	}
	return *link, err
}

// ShareLinkElement names the element of a link.
func ShareLinkElement(link core.ShareLink) (kind core.ElementType, id int64) {
	if link.DocumentID != nil {
		return core.ElementDocument, *link.DocumentID
	}
	if link.AssetID != nil {
		return core.ElementAsset, *link.AssetID
	}
	return "", 0
}

// Open resolves a token to its link and the current rights of its creator.
// Every reason to refuse is ErrNotFound: a visitor learns nothing from it.
func (s *ShareLinkService) Open(ctx context.Context, token string) (core.ShareLink, core.UserAccess, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return core.ShareLink{}, core.UserAccess{}, core.ErrNotFound
	}
	link, err := s.Store.ByToken(ctx, shareTokenHash(token))
	if err != nil {
		return core.ShareLink{}, core.UserAccess{}, err
	}
	if link == nil {
		return core.ShareLink{}, core.UserAccess{}, core.ErrNotFound
	}
	user, err := s.Users.FindUser(ctx, link.CreatedBy)
	if err != nil {
		return core.ShareLink{}, core.UserAccess{}, err
	}
	if user == nil || !user.Active {
		return core.ShareLink{}, core.UserAccess{}, core.ErrNotFound
	}
	access, err := s.Users.Access(ctx, link.CreatedBy)
	if err != nil {
		return core.ShareLink{}, core.UserAccess{}, err
	}
	kind, id := ShareLinkElement(*link)
	if _, _, err := s.authorize(ctx, access, kind, id); err != nil {
		if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrInvalid) {
			err = core.ErrNotFound
		}
		return core.ShareLink{}, core.UserAccess{}, err
	}
	return *link, access, nil
}

// Unlock checks a password. The attempt counts before the check, so
// parallel guesses cannot pass the limit. Once a lock has expired the
// counter starts a fresh window (RecordShareFailure), so the link is
// not kept locked against its legitimate visitors indefinitely.
func (s *ShareLinkService) Unlock(ctx context.Context, link core.ShareLink, password string) (bool, error) {
	key := "share:" + strconv.FormatInt(link.ID, 10)
	locked, _, err := s.Limiter.Locked(ctx, key)
	if err != nil {
		return false, err
	}
	if !locked {
		locked, err = s.Limiter.RecordShareFailure(ctx, key)
		if err != nil {
			return false, err
		}
	}
	if locked {
		return false, ErrShareThrottled
	}
	if password == "" || len(password) > shareLinkMaxPassword {
		return false, nil
	}
	ok, err := VerifyPassword(password, link.PasswordHash)
	if err == nil && ok {
		s.Limiter.Clear(ctx, key)
	}
	return ok, err
}

// Pass is the cookie value of a visitor who entered the password. Its key
// is the stored hash, so nobody can compute it from the link.
func (s *ShareLinkService) Pass(link core.ShareLink) string {
	return shareSignature(link.PasswordHash, "pass", link.TokenHash)
}

// Passed checks a cookie value; a link without a password needs none.
func (s *ShareLinkService) Passed(link core.ShareLink, value string) bool {
	return link.PasswordHash == "" || hmac.Equal([]byte(value), []byte(s.Pass(link)))
}

// Used counts one visit.
func (s *ShareLinkService) Used(ctx context.Context, link core.ShareLink) error {
	return s.Store.Touch(ctx, link.ID)
}

// FileSignature allows one file, in one size, inside a shared page. Without
// it a visitor could read every file that the creator of the link may see.
func (s *ShareLinkService) FileSignature(link core.ShareLink, assetID, size string) string {
	if s.Secret == "" {
		return ""
	}
	return shareSignature(s.Secret, "file", link.TokenHash, assetID, size)
}

// FileAllowed checks the signature of a file address.
func (s *ShareLinkService) FileAllowed(link core.ShareLink, assetID, size, signature string) bool {
	want := s.FileSignature(link, assetID, size)
	return want != "" && hmac.Equal([]byte(signature), []byte(want))
}

func shareSignature(key string, parts ...string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte("share\x00" + strings.Join(parts, "\x00")))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func shareTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
