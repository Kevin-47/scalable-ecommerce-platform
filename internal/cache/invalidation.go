// Package cache provides Redis-backed caching and distributed invalidation.
// Author: kevingeorge
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const invalidationChannel = "cache:invalidate"

// InvalidationEvent is broadcast via Redis Pub/Sub to evict stale keys across regions/nodes.
type InvalidationEvent struct {
	Key       string    `json:"key,omitempty"`
	Prefix    string    `json:"prefix,omitempty"`
	Region    string    `json:"region,omitempty"`
	OriginID  string    `json:"origin_id"`
	Timestamp time.Time `json:"timestamp"`
}

// DistributedInvalidator coordinates cache eviction across multiple instances/regions via Redis Pub/Sub.
type DistributedInvalidator struct {
	client   *redis.Client
	cache    Cache
	region   string
	originID string
	channel  string
}

// NewDistributedInvalidator creates a DistributedInvalidator bound to a Redis client and Cache.
func NewDistributedInvalidator(client *redis.Client, cacheImpl Cache, region string) (*DistributedInvalidator, error) {
	if client == nil {
		return nil, errors.New("redis client must not be nil")
	}
	if region == "" {
		region = "default"
	}
	return &DistributedInvalidator{
		client:   client,
		cache:    cacheImpl,
		region:   region,
		originID: uuid.NewString(),
		channel:  invalidationChannel,
	}, nil
}

// OriginID returns this node's unique identifier used to skip self-originated broadcasts.
func (d *DistributedInvalidator) OriginID() string {
	return d.originID
}

// PublishKey broadcasts a key invalidation event to all listening regions.
func (d *DistributedInvalidator) PublishKey(ctx context.Context, key string) error {
	return d.publish(ctx, &InvalidationEvent{
		Key:       key,
		Region:    d.region,
		OriginID:  d.originID,
		Timestamp: time.Now().UTC(),
	})
}

func (d *DistributedInvalidator) publish(ctx context.Context, ev *InvalidationEvent) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("failed to marshal invalidation event: %w", err)
	}
	if err := d.client.Publish(ctx, d.channel, string(payload)).Err(); err != nil {
		return fmt.Errorf("failed to publish invalidation event: %w", err)
	}
	return nil
}

// Listen subscribes to invalidation events and deletes matching local cache keys until ctx is canceled.
func (d *DistributedInvalidator) Listen(ctx context.Context, onEvent func(InvalidationEvent)) error {
	pubsub := d.client.Subscribe(ctx, d.channel)
	defer func() {
		if err := pubsub.Close(); err != nil {
			slog.Warn("Failed to close invalidation pubsub", slog.String("error", err.Error()))
		}
	}()

	if _, err := pubsub.Receive(ctx); err != nil {
		return fmt.Errorf("failed to subscribe to invalidation channel: %w", err)
	}

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			d.handleMessage(ctx, msg.Payload, onEvent)
		}
	}
}

func (d *DistributedInvalidator) handleMessage(ctx context.Context, payload string, onEvent func(InvalidationEvent)) {
	var ev InvalidationEvent
	if err := json.Unmarshal([]byte(payload), &ev); err != nil {
		slog.Warn("Invalid cache invalidation payload", slog.String("error", err.Error()))
		return
	}
	if ev.OriginID == d.originID {
		return
	}
	if d.cache != nil && ev.Key != "" {
		if err := d.cache.Delete(ctx, ev.Key); err != nil {
			slog.Warn("Failed to delete invalidated cache key", slog.String("key", ev.Key), slog.String("error", err.Error()))
		}
	}
	if onEvent != nil {
		onEvent(ev)
	}
}
