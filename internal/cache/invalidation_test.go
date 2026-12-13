// Package cache provides Redis-backed caching and distributed invalidation tests.
// Author: kevingeorge
package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/cache"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/config"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDistributedInvalidator(t *testing.T) {
	t.Parallel()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		assert.NoError(t, client.Close())
	})

	localCache := cache.NewRedisCache(client, &config.CacheConfig{DefaultTTL: time.Minute})
	require.NoError(t, localCache.Set(t.Context(), "product:42", "cached-product", time.Minute))

	publisher, err := cache.NewDistributedInvalidator(client, nil, "us-east-1")
	require.NoError(t, err)
	subscriber, err := cache.NewDistributedInvalidator(client, localCache, "eu-west-1")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	received := make(chan cache.InvalidationEvent, 1)
	go func() {
		assert.NoError(t, subscriber.Listen(ctx, func(ev cache.InvalidationEvent) {
			received <- ev
		}))
	}()

	// Give subscriber a brief moment to complete SUBSCRIBE handshake
	time.Sleep(30 * time.Millisecond)

	require.NoError(t, publisher.PublishKey(t.Context(), "product:42"))

	select {
	case ev := <-received:
		assert.Equal(t, "product:42", ev.Key)
		assert.Equal(t, "us-east-1", ev.Region)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for distributed cache invalidation event")
	}

	var val string
	found, err := localCache.Get(t.Context(), "product:42", &val)
	require.NoError(t, err)
	assert.False(t, found)
}
