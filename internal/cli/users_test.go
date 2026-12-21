package cli

import (
	"os"
	"strings"
	"testing"
)

func TestUserPasswordComesFromEnv(t *testing.T) {
	t.Setenv("TONKAGO_USER_PASSWORD", "")
	if err := os.Unsetenv("TONKAGO_USER_PASSWORD"); err != nil {
		t.Fatal(err)
	}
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
