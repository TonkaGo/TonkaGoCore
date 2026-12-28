package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestDocumentSiteSenderPrecedence(t *testing.T) {
	s := &MailService{config: Config{SMTPFrom: "default@example.org"}}
	unavailable := errors.New("site unavailable")
	s.SetSiteSender(func(_ context.Context, id int64) (string, error) {
		switch id {
		case 1:
			return "news@example.org", nil
		case 2:
			return "shop@example.net", nil
		case 3:
			return "", unavailable
		default:
			return "", nil
		}
	})
	for _, tc := range []struct {
		site       int64
		from, want string
	}{
		{1, "", "news@example.org"},
		{2, "", "shop@example.net"},
		{2, "orders@example.net", "orders@example.net"},
		{0, "", "default@example.org"},
		{4, "", "default@example.org"},
	} {
		got, err := s.senderOf(t.Context(), &core.Document{SiteID: tc.site, EmailFrom: tc.from})
		if err != nil || got != tc.want {
			t.Errorf("site %d got %q and %v, want %q", tc.site, got, err, tc.want)
		}
	}
	got, err := s.senderOf(t.Context(), &core.Document{SiteID: 3})
	if got != "" || !errors.Is(err, unavailable) {
		t.Fatalf("failed lookup returned %q and %v", got, err)
	}
	// The website above the document counts, not the stored site.
	s.SetDocumentSite(func(context.Context, *core.Document) (*core.Site, error) { return &core.Site{ID: 2}, nil })
	if got, err := s.senderOf(t.Context(), &core.Document{SiteID: 1}); err != nil || got != "shop@example.net" {
		t.Errorf("nested website got %q and %v", got, err)
	}
}
