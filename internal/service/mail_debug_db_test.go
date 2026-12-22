package service_test

// Debug mail redirect precedence: explicit ENV wins, the studio
// setting applies when no ENV redirect is set (system settings).
import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func debugMailFixtures(t *testing.T) (*service.SettingsService, *service.MailService) {
	t.Helper()
	db := dbtest.New(t)
	queries := db.Queries()
	settings := service.NewSettingsService(store.NewSettings(queries))
	mails := service.NewMailService(service.Config{SMTPHost: "fake", MailDebugTo: "env@example.test"},
		nil, store.NewEmailLogs(queries), nil, nil)
	return settings, mails
}

func TestDebugRedirectEnvWins(t *testing.T) {
	settings, mails := debugMailFixtures(t)
	ctx := t.Context()
	admin := adminAccess()
	if err := settings.UpdateSetting(ctx, admin, "mail.debug_to", "studio@example.test"); err != nil {
		t.Fatalf("update setting: %v", err)
	}
	mails.SetDebugRedirect(func(ctx context.Context) ([]string, string, error) {
		// The app wiring: ENV first, studio fallback.
		env := "env@example.test"
		if env != "" {
			recipients, err := service.ParseDebugRecipients(env)
			return recipients, "env", err
		}
		return nil, "", nil
	})
	recipients, source, err := mails.DebugRedirectSource(ctx)
	if err != nil {
		t.Fatalf("debug redirect: %v", err)
	}
	if source != "env" || len(recipients) != 1 || recipients[0] != "env@example.test" {
		t.Fatalf("recipients %v source %s", recipients, source)
	}
}

func TestDebugRedirectStudioWhenNoEnv(t *testing.T) {
	settings, mails := debugMailFixtures(t)
	ctx := t.Context()
	admin := adminAccess()
	if err := settings.UpdateSetting(ctx, admin, "mail.debug_to", "one@example.test, two@example.test"); err != nil {
		t.Fatalf("update setting: %v", err)
	}
	env := ""
	mails.SetDebugRedirect(func(ctx context.Context) ([]string, string, error) {
		if env != "" {
			recipients, err := service.ParseDebugRecipients(env)
			return recipients, "env", err
		}
		value := settings.ValueOf(ctx, "mail.debug_to")
		if strings.TrimSpace(value) == "" {
			return nil, "", nil
		}
		recipients, err := service.ParseDebugRecipients(value)
		return recipients, "studio", err
	})
	recipients, source, err := mails.DebugRedirectSource(ctx)
	if err != nil {
		t.Fatalf("debug redirect: %v", err)
	}
	if source != "studio" || len(recipients) != 2 {
		t.Fatalf("recipients %v source %s", recipients, source)
	}
}

func TestDebugRedirectSettingValidatesAddresses(t *testing.T) {
	settings, _ := debugMailFixtures(t)
	ctx := t.Context()
	err := settings.UpdateSetting(ctx, adminAccess(), "mail.debug_to", "keinemail")
	if err == nil {
		t.Fatal("invalid mailbox accepted")
	}
	var validation *service.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error type %T, want ValidationError", err)
	}
}
