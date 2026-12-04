// Redis cache: go-redis backed implementation of the Cache interface
// with tag sets (tag:<tag> holds the member keys; slightly longer TTL
// than the entries so invalidation finds them).
package cache

import (
	"context"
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
	if err == redis.Nil {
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
	if err := r.client.Set(ctx, r.prefix+key, value, ttl).Err(); err != nil {
		return fmt.Errorf("cache set: %w", err)
	}
	// Tag sets live slightly longer than the entries so the members can
	// still be listed for invalidation after the entry expired.
	tagTTL := ttl + time.Minute
	for _, tag := range tags {
		if err := r.client.SAdd(ctx, r.prefix+"tag:"+tag, key).Err(); err != nil {
			return fmt.Errorf("cache tag: %w", err)
		}
		if err := r.client.Expire(ctx, r.prefix+"tag:"+tag, tagTTL).Err(); err != nil {
			return fmt.Errorf("cache tag ttl: %w", err)
		}
	}
	return nil
}

func (r *Redis) Delete(ctx context.Context, key string) error {
	if err := r.client.Del(ctx, r.prefix+key).Err(); err != nil {
		return fmt.Errorf("cache delete: %w", err)
	}
	return nil
}

func (r *Redis) InvalidateTags(ctx context.Context, tags ...string) error {
	for _, tag := range tags {
		tagKey := r.prefix + "tag:" + tag
		members, err := r.client.SMembers(ctx, tagKey).Result()
		if err != nil {
			return fmt.Errorf("cache tag members: %w", err)
		}
		keys := make([]string, 0, len(members)+1)
		for _, member := range members {
			keys = append(keys, r.prefix+member)
		}
		keys = append(keys, tagKey)
		if err := r.client.Del(ctx, keys...).Err(); err != nil {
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
