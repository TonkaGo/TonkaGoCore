package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/cache"
)

func TestMemoryRoundtripAndTagInvalidation(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	defer func() { _ = store.Close() }()

	if err := store.Set(ctx, "ssr:/a", "<html>a</html>", time.Minute, "site:1"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := store.Set(ctx, "ssr:/b", "<html>b</html>", time.Minute, "site:2"); err != nil {
		t.Fatalf("set: %v", err)
	}

	value, ok, err := store.Get(ctx, "ssr:/a")
	if err != nil || !ok || value != "<html>a</html>" {
		t.Fatalf("get = %q, %v, %v", value, ok, err)
	}

	if err := store.InvalidateTags(ctx, "site:1"); err != nil {
		t.Fatalf("invalidate: %v", err)
	}
	if _, ok, _ := store.Get(ctx, "ssr:/a"); ok {
		t.Fatal("tagged entry must be gone")
	}
	if _, ok, _ := store.Get(ctx, "ssr:/b"); !ok {
		t.Fatal("other entries must survive")
	}

	if err := store.Clear(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, ok, _ := store.Get(ctx, "ssr:/b"); ok {
		t.Fatal("clear must remove everything")
	}
}

func TestMemoryExpiry(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	defer func() { _ = store.Close() }()

	if err := store.Set(ctx, "k", "v", 10*time.Millisecond, "t"); err != nil {
		t.Fatalf("set: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if _, ok, _ := store.Get(ctx, "k"); ok {
		t.Fatal("expired entry must not be served")
	}
}

func TestMemoryDeleteAndClose(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()

	if err := store.Set(ctx, "k", "v", time.Minute); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := store.Delete(ctx, "k"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok, _ := store.Get(ctx, "k"); ok {
		t.Fatal("deleted entry must be gone")
	}

	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := store.Set(ctx, "k", "v", time.Minute); err == nil {
		t.Fatal("set after close must fail")
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}
