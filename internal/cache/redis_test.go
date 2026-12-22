package cache_test

// Redis integration test; runs when TEST_REDIS_URL is set (throwaway
// container: docker run -d -p 6379:6379 redis:7-alpine and export
// TEST_REDIS_URL=redis://localhost:6379).
import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/cache"
)

func TestRedisRoundtripAndTagInvalidation(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	store, err := cache.NewRedis(ctx, url, "tonkago-test:")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = store.Close() }()
	if err := store.Clear(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}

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

	if err := store.Delete(ctx, "ssr:/b"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok, _ := store.Get(ctx, "ssr:/b"); ok {
		t.Fatal("deleted entry must be gone")
	}
	if err := store.Clear(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}
}
