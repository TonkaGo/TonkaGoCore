package tonkago

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func clearTonkaGoEnv(t *testing.T) {
	t.Helper()
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "TONKAGO_") {
			key, _, _ := strings.Cut(env, "=")
			_ = os.Unsetenv(key)
		}
	}
}

func TestDispatchesVersionAndHelp(t *testing.T) {
	clearTonkaGoEnv(t)

	var stdout bytes.Buffer
	if err := Run([]string{"version"}, &stdout); err != nil {
		t.Fatalf("version: %v", err)
	}
	if got := stdout.String(); got != fmt.Sprintf("tonkago %s\n", version) {
		t.Fatalf("version output = %q", got)
	}

	stdout.Reset()
	if err := Run([]string{"--version"}, &stdout); err != nil {
		t.Fatalf("--version: %v", err)
	}
	if !strings.Contains(stdout.String(), "tonkago") {
		t.Fatalf("--version output = %q", stdout.String())
	}

	stdout.Reset()
	if err := Run([]string{"help"}, &stdout); err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(stdout.String(), "tonkago serve") {
		t.Fatalf("help output = %q", stdout.String())
	}

	stdout.Reset()
	if err := Run([]string{"cache", "clear"}, &stdout); err != nil {
		t.Fatalf("cache clear: %v", err)
	}
	if got := stdout.String(); !strings.Contains(got, "cache: no Redis configured") {
		t.Fatalf("cache clear output = %q", got)
	}
}

func TestUnknownCommandPrintsHelp(t *testing.T) {
	err := Run([]string{"nonsense"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "unknown command: nonsense") || !strings.Contains(err.Error(), "tonkago serve") {
		t.Fatalf("err = %v", err)
	}

	if err := Run([]string{"cache"}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "unknown command: cache") {
		t.Fatalf("cache without clear = %v", err)
	}
}

func TestUserPasswordComesFromEnv(t *testing.T) {
	clearTonkaGoEnv(t)
	_, err := userPassword()
	if err == nil || !strings.Contains(err.Error(), "set TONKAGO_USER_PASSWORD") {
		t.Fatalf("missing password = %v", err)
	}

	t.Setenv("TONKAGO_USER_PASSWORD", "short")
	_, err = userPassword()
	if err == nil || !strings.Contains(err.Error(), "TONKAGO_USER_PASSWORD must be at least 8 characters") {
		t.Fatalf("short password = %v", err)
	}

	t.Setenv("TONKAGO_USER_PASSWORD", "long-enough-password")
	password, err := userPassword()
	if err != nil || password != "long-enough-password" {
		t.Fatalf("valid password = %q, err %v", password, err)
	}
}

func TestMigrateAndStatus(t *testing.T) {
	db := dbtest.New(t)
	t.Setenv("TONKAGO_DATABASE_URL", db.URL)

	var stdout bytes.Buffer
	if err := Run([]string{"migrate"}, &stdout); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// The test database is migrated already: every set reports it per line.
	if got := stdout.String(); !strings.HasPrefix(got, "[core] ") {
		t.Fatalf("migrate output = %q", got)
	}

	stdout.Reset()
	if err := Run([]string{"migrate", "status"}, &stdout); err != nil {
		t.Fatalf("migrate status: %v", err)
	}
	// The applied count follows the migrations folder; the invariant is
	// that every migration applied and none is pending.
	status := stdout.String()
	if !strings.Contains(status, "pending: 0") {
		t.Fatalf("status output = %q", status)
	}
	matches := regexp.MustCompile(`applied: (\d+), pending: 0`).FindStringSubmatch(status)
	if matches == nil {
		t.Fatalf("status output = %q", status)
	}
	applied, err := strconv.Atoi(matches[1])
	if err != nil || applied == 0 {
		t.Fatalf("applied count = %q", status)
	}
	// Status lists every pending migration plus the last 5 applied ones.
	entries := strings.Count(status, "  ok  ")
	if want := min(applied, 5); entries != want {
		t.Fatalf("status rows = %d, want %d", entries, want)
	}
}

func TestUserLifecycle(t *testing.T) {
	db := dbtest.New(t)
	t.Setenv("TONKAGO_DATABASE_URL", db.URL)
	t.Setenv("TONKAGO_USER_PASSWORD", "Korrekt-Pferd-42-Batterie!")

	var stdout bytes.Buffer
	if err := Run([]string{"user", "create", "alice", "alice@example.com", "Alice", "--admin"}, &stdout); err != nil {
		t.Fatalf("user create: %v", err)
	}
	if !strings.Contains(stdout.String(), "created user alice (id 1)") {
		t.Fatalf("create output = %q", stdout.String())
	}

	stdout.Reset()
	if err := Run([]string{"user", "list"}, &stdout); err != nil {
		t.Fatalf("user list: %v", err)
	}
	if !strings.Contains(stdout.String(), "1\talice\talice@example.com") {
		t.Fatalf("list output = %q", stdout.String())
	}

	stdout.Reset()
	if err := Run([]string{"user", "reset-password", "alice"}, &stdout); err != nil {
		t.Fatalf("reset-password: %v", err)
	}
	if !strings.Contains(stdout.String(), "password updated for alice") {
		t.Fatalf("reset output = %q", stdout.String())
	}

	if err := Run([]string{"user", "bogus"}, &stdout); err == nil ||
		!strings.Contains(err.Error(), "unknown user subcommand: bogus") {
		t.Fatalf("bogus subcommand = %v", err)
	}
}

func TestServeSmoke(t *testing.T) {
	db := dbtest.New(t)

	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", db.URL)
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))
	bindAddr := freePort(t)
	t.Setenv("TONKAGO_BIND_ADDR", bindAddr)
	t.Setenv("TONKAGO_COOKIE_SECURE", "false")
	t.Setenv("TONKAGO_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	t.Setenv("TONKAGO_ADMIN_DIST_DIR", "studio/dist")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, nil, nil, nil, nil, nil, nil) }()

	client := &http.Client{Timeout: 2 * time.Second}
	baseURL := "http://" + bindAddr

	deadline := time.Now().Add(15 * time.Second)
	healthy := false
	for time.Now().Before(deadline) {
		response, err := client.Get(baseURL + "/healthz")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				healthy = true
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !healthy {
		cancel()
		err := <-done
		if err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, context.Canceled) {
			t.Fatalf("serve returned: %v", err)
		}
		t.Fatal("server did not become healthy")
	}

	response, err := client.Get(baseURL + "/readyz")
	if err != nil {
		t.Fatalf("readyz: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("readyz status = %d", response.StatusCode)
	}

	request, err := http.NewRequest(http.MethodGet, baseURL+"/admin", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	// Do not follow the redirect; the test asserts on it directly.
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err = client.Do(request)
	if err != nil {
		t.Fatalf("admin: %v", err)
	}
	adminBody, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	// /admin serves the built TonkaGo-Studio.
	if response.StatusCode != http.StatusOK {
		t.Fatalf("admin status = %d, want 200, body %q", response.StatusCode, adminBody)
	}
	if !strings.Contains(string(adminBody), "TonkaGo-Studio") {
		t.Fatalf("admin body = %q", adminBody)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, context.Canceled) {
			t.Fatalf("serve returned: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not shut down")
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}
