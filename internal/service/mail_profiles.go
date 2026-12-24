package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"go.yaml.in/yaml/v3"
)

type smtpProfile struct {
	DSNEnv     string   `yaml:"dsn_env"`
	Sites      []string `yaml:"sites"`
	connection mail.Config
}
type smtpProfiles struct {
	Default    string                  `yaml:"default"`
	Transports map[string]*smtpProfile `yaml:"transports"`
}

func loadSMTPProfiles() (*smtpProfiles, error) {
	path := os.Getenv("TONKAGO_MAILER_CONFIG")
	if path == "" {
		path = "config/mailer.yaml"
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) && os.Getenv("TONKAGO_MAILER_CONFIG") == "" {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("cannot read mailer configuration")
	}
	defer func() { _ = f.Close() }()
	var file struct {
		Mailer smtpProfiles `yaml:"mailer"`
	}
	decoder := yaml.NewDecoder(f)
	decoder.KnownFields(true)
	if decoder.Decode(&file) != nil || !errors.Is(decoder.Decode(new(any)), io.EOF) || len(file.Mailer.Transports) == 0 {
		return nil, errors.New("invalid mailer configuration")
	}
	m := &file.Mailer
	key := regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$")
	env := regexp.MustCompile("^[A-Z_][A-Z0-9_]*$")
	for name, p := range m.Transports {
		if !key.MatchString(name) || p == nil || !env.MatchString(p.DSNEnv) || slices.Contains(p.Sites, "") || p.Sites != nil && len(p.Sites) == 0 {
			return nil, errors.New("invalid SMTP profile")
		}
		if len(m.Transports) == 1 && m.Default == "" {
			m.Default = name
		}
		u, err := url.Parse(os.Getenv(p.DSNEnv))
		if err != nil || u.Scheme != "smtp" || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User == nil {
			return nil, fmt.Errorf("invalid SMTP DSN for %s", name)
		}
		password, ok := u.User.Password()
		port, err := strconv.Atoi(u.Port())
		if !ok || password == "" || u.User.Username() == "" || err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid SMTP credentials or port for %s", name)
		}
		p.connection = mail.Config{Host: u.Hostname(), Port: port, Username: u.User.Username(), Password: password, RequireTLS: true}
	}
	if m.Transports[m.Default] == nil {
		return nil, errors.New("unknown default SMTP transport")
	}
	return m, nil
}

func (s *MailService) SetMailSite(fn func(context.Context, int64) (*core.Site, error)) {
	s.mailSite = fn
}
func (s *MailService) ProfileNames() []string {
	if s == nil || s.config.profiles == nil {
		return nil
	}
	var names []string
	for key := range s.config.profiles.Transports {
		names = append(names, key)
	}
	slices.Sort(names)
	return names
}
func (s *MailService) Profiles(site *core.Site, access *core.UserAccess) []string {
	var names []string
	for _, key := range s.ProfileNames() {
		p := s.config.profiles.Transports[key]
		if len(p.Sites) > 0 && !slices.Contains(p.Sites, site.Key) {
			continue
		}
		if access == nil || access.AllowsSite("smtp.send."+key, site.ID) {
			names = append(names, key)
		}
	}
	return names
}

func (s *MailService) CheckSiteProfile(ctx context.Context, id int64, key string, user core.UserAccess) error {
	if key == "" && user.IsAdmin {
		return nil
	}
	if s == nil || s.config.profiles == nil {
		return core.ErrForbidden
	}
	if key == "" {
		key = s.config.profiles.Default
	}
	_, err := s.ResolveProfile(ctx, id, key, &user)
	return err
}

// ResolveProfile never substitutes another account for an explicit choice.
func (s *MailService) ResolveProfile(ctx context.Context, id int64, requested string, access *core.UserAccess) (string, error) {
	if s == nil {
		return "", core.ErrForbidden
	}
	if s.config.profiles == nil {
		if requested != "" {
			return "", core.ErrForbidden
		}
		return "", nil
	}
	if id <= 0 || s.mailSite == nil {
		return "", core.ErrForbidden
	}
	site, err := s.mailSite(ctx, id)
	if err != nil {
		return "", err
	}
	if site == nil {
		return "", core.ErrForbidden
	}
	if requested == "" {
		requested = site.MailProfile
	}
	if requested == "" {
		requested = s.config.profiles.Default
		if possible := s.Profiles(site, nil); len(possible) == 1 {
			requested = possible[0]
		}
	}
	if !slices.Contains(s.Profiles(site, access), requested) {
		return "", core.ErrForbidden
	}
	return requested, nil
}
func (s *MailService) smtpConnection(name string) (mail.Config, error) {
	c := s.config
	if c.profiles != nil {
		if name == "" {
			name = c.profiles.Default
		}
		if p := c.profiles.Transports[name]; p != nil {
			return p.connection, nil
		}
		return mail.Config{}, core.ErrForbidden
	}
	if strings.TrimSpace(name) != "" {
		return mail.Config{}, core.ErrForbidden
	}
	return mail.Config{Host: c.SMTPHost, Port: c.SMTPPort, Username: c.SMTPUsername, Password: c.SMTPPassword, RequireTLS: c.SMTPRequireTLS}, nil
}

func (s *MailService) ProfileChoices(ctx context.Context, id int64, user core.UserAccess) ([]string, error) {
	if s.config.profiles == nil {
		return nil, nil
	}
	if s.mailSite == nil {
		return nil, core.ErrForbidden
	}
	site, err := s.mailSite(ctx, id)
	if err != nil {
		return nil, err
	}
	if site == nil {
		return nil, core.ErrForbidden
	}
	return s.Profiles(site, &user), nil
}
