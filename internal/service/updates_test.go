package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUpdates(t *testing.T) {
	body := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	var released map[string]string
	var announced []string
	updates := Updates{
		URL: server.URL, Client: NewVersionListClient(),
		Installed: []InstalledPart{
			{"core", "TonkaGo Core", "2026.12.2"}, {"studio", "TonkaGo Studio", "2026.12.0"},
			{"shop", "Shop", "2026.12.0"}, {"own", "Own", ""}, {"dev", "Dev", "dev"},
		},
		Released:  func(context.Context) (map[string]string, error) { return released, nil },
		Remember:  func(_ context.Context, list map[string]string) error { released = list; return nil },
		Announced: func(context.Context) ([]string, error) { return announced, nil },
	}
	check := func(want ...AvailableUpdate) {
		t.Helper()
		got, err := updates.Available(context.Background())
		if err != nil || len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("updates = %+v, %v, want %+v", got, err, want)
		}
	}
	check() // nothing known yet

	// Older, equal, unknown and broken versions say nothing.
	body = `{"core":"2026.12.2","studio":"2026.11.9","own":"2027.1.0","dev":"2027.1.0","forms":"2027.1.0","shop":"9.9.9 see https://evil.example"}`
	if err := updates.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	check()
	if _, kept := released["forms"]; kept || released["shop"] != "" {
		t.Errorf("remembered %v", released)
	}

	body = `{"core":"2027.1.0","shop":"2026.12.4"}`
	if err := updates.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	announced = []string{"core 2026.12.1", "shop 2026.12.3", "studio 2026.12.1"}
	check(
		AvailableUpdate{"core", "TonkaGo Core", "2026.12.2", "2027.1.0", false},
		AvailableUpdate{"studio", "TonkaGo Studio", "2026.12.0", "2026.12.1", true},
		AvailableUpdate{"shop", "Shop", "2026.12.0", "2026.12.4", true},
	)
	parts, err := updates.Versions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, part := range parts {
		status[part.Part] = part.Status
	}
	if want := (map[string]string{"core": PartOutdated, "studio": PartInsecure, "shop": PartInsecure, "own": PartUnknown, "dev": PartUnknown}); !reflect.DeepEqual(status, want) {
		t.Errorf("states = %v", status)
	}
	// A failed look keeps what is known; an installed update disappears.
	body = "<html>"
	if updates.Refresh(context.Background()) == nil {
		t.Error("a broken list was accepted")
	}
	updates.Installed = []InstalledPart{{"core", "TonkaGo Core", "2027.1.0"}}
	check()
	if parts, _ = updates.Versions(context.Background()); len(parts) != 1 || parts[0].Status != PartCurrent || parts[0].Version != "" {
		t.Errorf("versions = %+v", parts)
	}
	if parts = PartVersions(updates.Installed, nil, nil); parts[0].Status != PartUnknown || parts[0].Installed != "2027.1.0" {
		t.Errorf("without the list = %+v", parts)
	}
}

func TestReadBackupStats(t *testing.T) {
	dir := t.TempDir()
	if stats, err := readBackupStats(dir); stats != nil || err != nil {
		t.Errorf("without a file: %v, %v", stats, err)
	}
	file := filepath.Join(dir, backupsFile)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"bytes":3600000000,"count":12,"measured_at":"2026-12-31T08:00:00Z"}`)
	if stats, err := readBackupStats(dir); err != nil || stats.Bytes != 3600000000 || stats.Count != 12 || stats.MeasuredAt.Year() != 2026 {
		t.Errorf("stats = %+v, %v", stats, err)
	}
	for _, broken := range []string{"", "<html>", `{"bytes":-1}`} {
		write(broken)
		if stats, err := readBackupStats(dir); stats != nil || err == nil {
			t.Errorf("%q was accepted: %+v", broken, stats)
		}
	}
	// A link must not lead out of the data directory.
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte(`{"bytes":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Skip(err)
	}
	if stats, err := readBackupStats(dir); stats != nil || err == nil {
		t.Errorf("followed a link: %+v", stats)
	}
}
