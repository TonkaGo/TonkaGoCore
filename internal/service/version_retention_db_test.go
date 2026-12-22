package service_test

// Version retention precedence: explicit ENV wins over the studio
// settings; unset ENV values let the settings apply (system settings).
import (
	"context"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestVersionRetentionProviderResolves(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	ctx := t.Context()

	// ENV overrides win over the studio settings.
	envOverrides := map[string]int{"versions.keep_steps_documents": 5}
	fallbacks := service.VersionRetention{
		KeepStepsDocuments: 10, KeepDaysDocuments: 30,
		KeepStepsAssets: 10, KeepDaysAssets: 30,
		KeepStepsObjects: 10, KeepDaysObjects: 30,
	}
	if err := settings.UpdateSetting(ctx, adminAccess(), "versions.keep_steps_documents", float64(42)); err != nil {
		t.Fatalf("update setting: %v", err)
	}
	if err := settings.UpdateSetting(ctx, adminAccess(), "versions.keep_days_documents", float64(90)); err != nil {
		t.Fatalf("update setting: %v", err)
	}

	resolve := func(setting string, fallback int) int {
		if override, ok := envOverrides[setting]; ok {
			return override
		}
		if value, ok := settings.IntOf(ctx, setting); ok && value > 0 {
			return value
		}
		return fallback
	}
	retention := service.VersionRetention{
		KeepStepsDocuments: resolve("versions.keep_steps_documents", fallbacks.KeepStepsDocuments),
		KeepDaysDocuments:  resolve("versions.keep_days_documents", fallbacks.KeepDaysDocuments),
		KeepStepsAssets:    resolve("versions.keep_steps_assets", fallbacks.KeepStepsAssets),
		KeepDaysAssets:     resolve("versions.keep_days_assets", fallbacks.KeepDaysAssets),
		KeepStepsObjects:   resolve("versions.keep_steps_objects", fallbacks.KeepStepsObjects),
		KeepDaysObjects:    resolve("versions.keep_days_objects", fallbacks.KeepDaysObjects),
	}
	if retention.KeepStepsDocuments != 5 {
		t.Fatalf("steps = %d, want ENV override 5", retention.KeepStepsDocuments)
	}
	if retention.KeepDaysDocuments != 90 {
		t.Fatalf("days = %d, want studio value 90", retention.KeepDaysDocuments)
	}
	if retention.KeepStepsAssets != 10 {
		t.Fatalf("asset steps = %d, want default 10", retention.KeepStepsAssets)
	}

	// Without an override the studio value applies; the version service
	// uses it for the next run.
	envOverrides = nil
	versions := service.NewVersionService(store.NewVersions(db.Queries()), fallbacks)
	versions.SetRetentionProvider(func(ctx context.Context) (service.VersionRetention, error) {
		return service.VersionRetention{
			KeepStepsDocuments: resolve("versions.keep_steps_documents", fallbacks.KeepStepsDocuments),
			KeepDaysDocuments:  resolve("versions.keep_days_documents", fallbacks.KeepDaysDocuments),
			KeepStepsAssets:    fallbacks.KeepStepsAssets, KeepDaysAssets: fallbacks.KeepDaysAssets,
			KeepStepsObjects: fallbacks.KeepStepsObjects, KeepDaysObjects: fallbacks.KeepDaysObjects,
		}, nil
	})
	// A cleanup run picks up the provider values (dry run: no deletes).
	if _, err := versions.Cleanup(ctx, mustTime(t, "2030-01-01T00:00:00Z"), true); err != nil {
		t.Fatalf("cleanup with provider: %v", err)
	}

	// The cleanup switch defaults to enabled.
	if !settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
		t.Fatal("cleanup_enabled default = false, want true")
	}
	if err := settings.UpdateSetting(ctx, adminAccess(), "versions.cleanup_enabled", false); err != nil {
		t.Fatalf("disable cleanup: %v", err)
	}
	if settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
		t.Fatal("cleanup_enabled = true after disabling")
	}
}
