package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle/outbound"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/semver"
)

// SecurityNoticesURL lists the versions that closed security holes. It must
// keep working for every version that was ever released.
const SecurityNoticesURL = "https://docs.tonkago.com/security.json"

const maxSecurityNotices = 64 << 10

var releasedVersion = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,6}){2}$`)

// SecurityNotices tells administrators that an installed part has a known
// security hole. It takes only the part and the version from the list, never
// a text or a link: whoever changed the file could not address anybody.
type SecurityNotices struct {
	URL       string
	Installed map[string]string // part (core, studio, bundle key) to version
	Client    *http.Client
	Users     LicenseNoticeUsers
	Notify    func(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error)
	// Announced and Remember keep what administrators know already.
	Announced func(ctx context.Context) ([]string, error)
	Remember  func(ctx context.Context, announced []string) error
}

// NewSecurityNoticesClient follows no redirect to another host.
func NewSecurityNoticesClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: outbound.SameOriginRedirect}
}

// Run announces each security update once and returns the number of new ones.
func (n SecurityNotices) Run(ctx context.Context) (int, error) {
	fixed, err := n.read(ctx)
	if err != nil {
		return 0, fmt.Errorf("security notices: %w", err)
	}
	var open []string
	for part, installed := range n.Installed {
		version := fixed[part]
		if _, known := semver.Parse(installed); !known || !releasedVersion.MatchString(version) || semver.Compare(installed, version) >= 0 {
			continue
		}
		open = append(open, part+" "+version)
	}
	if len(open) == 0 {
		return 0, nil
	}
	slices.Sort(open)
	announced, err := n.Announced(ctx)
	if err != nil {
		return 0, fmt.Errorf("announced security updates: %w", err)
	}
	fresh := slices.DeleteFunc(slices.Clone(open), func(entry string) bool { return slices.Contains(announced, entry) })
	if len(fresh) == 0 {
		return 0, nil
	}
	users, err := n.Users.List(ctx)
	if err != nil {
		return 0, fmt.Errorf("recipients of security updates: %w", err)
	}
	for _, user := range users {
		if !user.Active || !user.IsAdmin {
			continue
		}
		body := ""
		for _, entry := range fresh {
			body += entry + "\n"
		}
		body += messages.Localize(user.Language, "These versions close security holes. Install them soon with: tonkago update")
		if _, err := n.Notify(ctx, user.ID, messages.Localize(user.Language, "Security update available"), body, "security"); err != nil {
			return 0, fmt.Errorf("notify about security update: %w", err)
		}
	}
	if err := n.Remember(ctx, open); err != nil {
		return 0, fmt.Errorf("remember security updates: %w", err)
	}
	return len(fresh), nil
}

// read returns the version that closed the last hole of each part.
func (n SecurityNotices) read(ctx context.Context) (map[string]string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, n.URL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "TonkaGo") // no version: it would name the hole
	response, err := n.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", response.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxSecurityNotices+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxSecurityNotices {
		return nil, fmt.Errorf("the list is larger than %d bytes", maxSecurityNotices)
	}
	var fixed map[string]string
	if err := json.Unmarshal(content, &fixed); err != nil {
		return nil, err
	}
	return fixed, nil
}
