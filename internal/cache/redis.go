// Redis cache: go-redis backed implementation of the Cache interface
// with tag sets (tag:<tag> holds the member keys; slightly longer TTL
// than the entries so invalidation finds them).
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis stores entries in Redis; tags map to SETs of member keys. Every
// call must carry a context so operations respect deadlines.
type Redis struct {
	client *redis.Client
	prefix string
}

// NewRedis connects to the given URL (redis://host:port). The prefix
// namespaces all keys (default "tonkago:").
func NewRedis(ctx context.Context, url, prefix string) (*Redis, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	options.ContextTimeoutEnabled = true
	client := redis.NewClient(options)
	ping, err := client.Ping(ctx).Result()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect redis: %w", err)
	}
	_ = ping
	if prefix == "" {
		prefix = "tonkago:"
	}
	return &Redis{client: client, prefix: prefix}, nil
}

func (r *Redis) Get(ctx context.Context, key string) (string, bool, error) {
	value, err := r.client.Get(ctx, r.prefix+key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cache get: %w", err)
	}
	return value, true, nil
}

func (r *Redis) Set(ctx context.Context, key, value string, ttl time.Duration, tags ...string) error {
	if ttl <= 0 {
		ttl = time.Hour
	}
	// Entry and tags in one transaction: an invalidation between the two
	// writes would otherwise miss the fresh entry.
	_, err := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, r.prefix+key, value, ttl)
		// Tag sets live slightly longer than the entries so the members
		// can still be listed for invalidation after the entry expired.
		for _, tag := range tags {
			pipe.SAdd(ctx, r.prefix+"tag:"+tag, key)
			pipe.Expire(ctx, r.prefix+"tag:"+tag, ttl+time.Minute)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cache set: %w", err)
	}
	return nil
}

func (r *Redis) Delete(ctx context.Context, key string) error {
	if err := r.client.Del(ctx, r.prefix+key).Err(); err != nil {
		return fmt.Errorf("cache delete: %w", err)
	}
	return nil
}

// invalidateTag drops the members of a tag and the tag itself in one
// step: an entry added in between would lose its tag and survive. The
// keys go in blocks, unpack() has a limit.
var invalidateTag = redis.NewScript(`
local members = redis.call("SMEMBERS", KEYS[1])
for first = 1, #members, 1000 do
  local block = {}
  for index = first, math.min(first + 999, #members) do
    block[#block + 1] = ARGV[1] .. members[index]
  end
  redis.call("DEL", unpack(block))
end
return redis.call("DEL", KEYS[1])
`)

func (r *Redis) InvalidateTags(ctx context.Context, tags ...string) error {
	for _, tag := range tags {
		if err := invalidateTag.Run(ctx, r.client, []string{r.prefix + "tag:" + tag}, r.prefix).Err(); err != nil {
			return fmt.Errorf("cache invalidate: %w", err)
		}
	}
	return nil
}

func (r *Redis) Clear(ctx context.Context) error {
	keys := make([]string, 0, 64)
	var cursor uint64
	for {
		page, next, err := r.client.Scan(ctx, cursor, r.prefix+"*", 100).Result()
		if err != nil {
			return fmt.Errorf("cache scan: %w", err)
		}
		keys = append(keys, page...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	if len(keys) > 0 {
		if err := r.client.Del(ctx, keys...).Err(); err != nil {
			return fmt.Errorf("cache clear: %w", err)
		}
	}
	return nil
}

func (r *Redis) Close() error {
	return r.client.Close()
}
