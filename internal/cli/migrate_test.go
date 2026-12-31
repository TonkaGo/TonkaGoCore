package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// The list needs no database: scripts read it to prepare one.
func TestMigrateListsBundles(t *testing.T) {
	t.Setenv("TONKAGO_DATABASE_URL", "")
	var out strings.Builder
	sets := []store.MigrationSet{{Name: "core"}, {Name: "ai", Bundle: true}, {Name: "seo", Bundle: true}}
	err := Migrate(context.Background(), []string{"bundles"}, &out, func() []store.MigrationSet { return sets })
	if err != nil || out.String() != "ai\nseo\n" {
		t.Fatalf("%q, %v", out.String(), err)
	}
}

func TestParseMigrateArgs(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		want    migrateArgs
		wantErr string
	}{
		{args: nil, want: migrateArgs{action: "all"}},
		{args: []string{"status"}, want: migrateArgs{action: "status"}},
		{args: []string{"up", "--to", "75"}, want: migrateArgs{action: "up", target: 75}},
		{args: []string{"up", "--to=75", "--one"}, want: migrateArgs{action: "up", target: 75, one: true}},
		{args: []string{"down", "--yes", "--bundle", "shop"}, want: migrateArgs{action: "down", yes: true, bundle: "shop"}},
		{args: []string{"apply", "75", "down", "-y"}, want: migrateArgs{action: "apply", version: 75, yes: true}},
		{args: []string{"apply", "75", "up"}, want: migrateArgs{action: "apply", version: 75, up: true}},
		{args: []string{"up", "--to"}, wantErr: "needs a value"},
		{args: []string{"up", "--to", "x"}, wantErr: "invalid version"},
		{args: []string{"up", "--core", "--bundle", "shop"}, wantErr: "cannot be combined"},
		{args: []string{"apply", "75"}, wantErr: "apply needs"},
		{args: []string{"apply", "75", "sideways"}, wantErr: "up or down"},
		{args: []string{"status", "extra"}, wantErr: "unexpected argument"},
		{args: []string{"up", "--nope"}, wantErr: "unknown option"},
	} {
		got, err := parseMigrateArgs(tc.args)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%v: err = %v, want %q", tc.args, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%v: got %+v, %v; want %+v", tc.args, got, err, tc.want)
		}
	}
}

func TestSelectSets(t *testing.T) {
	all := []store.MigrationSet{{Name: "core"}, {Name: "shop", Bundle: true}, {Name: "ai", Bundle: true}}
	names := func(sets []store.MigrationSet) string {
		out := make([]string, len(sets))
		for i, set := range sets {
			out[i] = set.Name
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		parsed migrateArgs
		want   string
	}{
		{migrateArgs{action: "all"}, "core,shop,ai"},
		{migrateArgs{action: "status"}, "core,shop,ai"},
		{migrateArgs{action: "up", core: true}, "core"},
		{migrateArgs{action: "up", target: 80}, "core"},
		{migrateArgs{action: "down"}, "core"},
		{migrateArgs{action: "up", bundle: "ai"}, "ai"},
		{migrateArgs{action: "down", bundle: "shop"}, "shop"},
	} {
		got, err := selectSets(all, tc.parsed)
		if err != nil || names(got) != tc.want {
			t.Errorf("%+v: got %s, %v; want %s", tc.parsed, names(got), err, tc.want)
		}
	}
	if _, err := selectSets(all, migrateArgs{action: "up", bundle: "nope"}); err == nil || !strings.Contains(err.Error(), "shop, ai") {
		t.Errorf("unknown bundle error = %v", err)
	}
}
