package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	const script = "echo online >online\n"
	start := func(t *testing.T, docker string) project {
		p := site(t, docker)
		write(t, p, "scripts/update.sh", script)
		return p
	}
	online := func(p project) bool {
		_, err := os.Stat(p.path("online"))
		return err == nil
	}
	same := func(t *testing.T, p project) {
		t.Helper()
		if read(t, p, "go.mod") != goMod || read(t, p, "Dockerfile") != dockerfile || online(p) {
			t.Error("the project or the site changed")
		}
	}
	ctx := context.Background()

	t.Run("everything", func(t *testing.T) {
		p := start(t, newer+"esac\n")
		if err := p.update(ctx, nil, updateOptions{yes: true}); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p, "args"); !strings.HasSuffix(got, " sh "+coreModule+"@upgrade "+textModule+"@upgrade\n") {
			t.Errorf("docker got %s", got)
		}
		if !strings.Contains(read(t, p, "Dockerfile"), "core:2027.1.2") || !online(p) {
			t.Error("the site was not updated")
		}
	})
	t.Run("prepare", func(t *testing.T) {
		p := start(t, newer+"esac\n")
		if err := p.update(ctx, []string{"studio"}, updateOptions{yes: true, prepare: true}); err != nil {
			t.Fatal(err)
		}
		if online(p) || !strings.Contains(read(t, p, "Dockerfile"), "studio:2027.1.2") {
			t.Error("prepare touched the site or did not change the project")
		}
	})
	t.Run("check", func(t *testing.T) {
		p := start(t, newer+"*) echo built >built ;;\nesac\n")
		if err := p.update(ctx, nil, updateOptions{check: true}); err != nil {
			t.Fatal(err)
		}
		same(t, p)
		if _, err := os.Stat(p.path("built")); err == nil {
			t.Error("check built the project")
		}
	})
	t.Run("nothing new", func(t *testing.T) {
		p := start(t, "exit 0\n")
		if err := p.update(ctx, nil, updateOptions{yes: true}); err != nil {
			t.Fatal(err)
		}
		same(t, p)
	})
	t.Run("versions do not fit", func(t *testing.T) {
		p := start(t, newer+"*version*) exit 1 ;;\nesac\n")
		if err := p.update(ctx, nil, updateOptions{yes: true}); err == nil {
			t.Error("accepted")
		}
		same(t, p)
	})
	t.Run("no answer", func(t *testing.T) {
		stdin := os.Stdin
		defer func() { os.Stdin = stdin }()
		os.Stdin, _ = os.Open(os.DevNull)
		p := start(t, newer+"esac\n")
		if err := p.update(ctx, nil, updateOptions{}); err == nil {
			t.Error("updated without a yes")
		}
		same(t, p)
	})
	t.Run("unknown part", func(t *testing.T) {
		p := start(t, "echo started >online\n")
		for _, part := range []string{"shop", "-x", foreign, "https://example.com/x"} {
			if err := p.update(ctx, []string{part}, updateOptions{yes: true}); err == nil {
				t.Errorf("%s was accepted", part)
			}
		}
		same(t, p)
	})
}
