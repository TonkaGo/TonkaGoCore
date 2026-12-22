package service

import (
	"context"
	"errors"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSMTPProfileSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mailer.yaml")
	t.Setenv("TONKAGO_MAILER_CONFIG", path)
	t.Setenv("TG_MAIN", "smtp://editor:dummy@one.test:587")
	t.Setenv("TG_BULK", "smtp://sender:p%40ss@two.test:2525")
	if err := os.WriteFile(path, []byte(`mailer:
  default: main
  transports:
    main:
      dsn_env: TG_MAIN
    bulk:
      dsn_env: TG_BULK
      sites: [shop]
`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := loadSMTPProfiles()
	if err != nil {
		t.Fatal(err)
	}
	s := &MailService{config: Config{profiles: p}}
	s.SetMailSite(func(_ context.Context, id int64) (*core.Site, error) {
		if id == 1 {
			return &core.Site{ID: 1, Key: "shop", MailProfile: "bulk"}, nil
		}
		return &core.Site{ID: 2, Key: "news"}, nil
	})
	editor := &core.UserAccess{GlobalPermissions: map[string]bool{"smtp.send.main": true}}
	for _, tc := range []struct {
		site      int64
		requested string
		user      *core.UserAccess
		want      string
	}{
		{1, "", editor, ""}, {1, "main", editor, "main"}, {1, "", nil, "bulk"}, {2, "", editor, "main"}, {2, "bulk", &core.UserAccess{IsAdmin: true}, ""}, {1, "missing", nil, ""}, {1, "main", &core.UserAccess{}, ""},
	} {
		got, err := s.ResolveProfile(t.Context(), tc.site, tc.requested, tc.user)
		if got != tc.want || (tc.want == "" && !errors.Is(err, core.ErrForbidden)) || (tc.want != "" && err != nil) {
			t.Fatalf("site %d requested %s got %q %v", tc.site, tc.requested, got, err)
		}
	}
	editor.Sites = &core.SitePolicy{
		Roles:       map[int64]map[int64]bool{10: {1: true}, 11: {2: true}},
		Permissions: map[string][]int64{"smtp.send.main": {10}, "newsletters.manage": {11}},
		Roots:       []core.SiteBoundary{{ID: 1, Key: "shop", Path: "/shop"}, {ID: 2, Key: "news", Path: "/news"}},
	}
	if _, err = s.ResolveProfile(t.Context(), 2, "main", editor); !errors.Is(err, core.ErrForbidden) {
		t.Fatal("another role widened the SMTP site grant")
	}
	if got, checkErr := s.ResolveProfile(t.Context(), 1, "main", editor); checkErr != nil || got != "main" {
		t.Fatal("site-specific grant failed")
	}
	cfg, err := s.smtpConnection("bulk")
	if err != nil || cfg.Host != "two.test" || cfg.Password != "p@ss" || !cfg.RequireTLS {
		t.Fatal("wrong profile")
	}
	t.Setenv("TG_BULK", "smtp://sender:never-print@two.test:bad")
	if _, err = loadSMTPProfiles(); err == nil || strings.Contains(err.Error(), "never-print") {
		t.Fatal("invalid DSN accepted or leaked")
	}
}
