// Package queue provides asynchronous event queuing and worker pools backed by Redis Streams.
// Author: kevingeorge
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// EventType identifies the kind of asynchronous event placed on the queue.
type EventType string

const (
	// EventEmailNotification represents a decoupled transactional email delivery job.
	EventEmailNotification EventType = "email.notification"
	// EventWebhookRetry represents a retried webhook delivery job.
	EventWebhookRetry EventType = "webhook.retry"
	// EventOrderCreated is emitted when a new order is placed.
	EventOrderCreated EventType = "order.created"
	// EventPaymentSucceeded is emitted when a payment completes.
	EventPaymentSucceeded EventType = "payment.succeeded"
	// EventInventoryReserved is emitted when checkout reserves stock.
	EventInventoryReserved EventType = "inventory.reserved"
	// EventInventoryReleased is emitted when reserved stock is returned.
	EventInventoryReleased EventType = "inventory.released"

	defaultMaxAttempts = 3
	defaultBlockTime   = 100 * time.Millisecond
	defaultBatchSize   = 10
)

// Event represents a serializable background job payload.
type Event struct {
	ID          string          `json:"id"`
	Type        EventType       `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"max_attempts"`
	CreatedAt   time.Time       `json:"created_at"`
	StreamID    string          `json:"-"`
}

// EmailPayload is the standard payload for EventEmailNotification jobs.
type EmailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// WebhookRetryPayload is the standard payload for EventWebhookRetry jobs.
type WebhookRetryPayload struct {
	TargetURL string          `json:"target_url"`
	EventName string          `json:"event_name"`
	Body      json.RawMessage `json:"body"`
}

// Queue defines the contract for an async event queue.
type Queue interface {
	Enqueue(ctx context.Context, eventType EventType, payload any, maxAttempts int) (*Event, error)
	Consume(ctx context.Context, count int64) ([]*Event, error)
	Ack(ctx context.Context, streamID string) error
	RetryOrDeadLetter(ctx context.Context, event *Event, cause error) error
	DeadLetterLen(ctx context.Context) (int64, error)
	Close() error
}

// RedisStreamConfig holds configuration for RedisStreamQueue.
type RedisStreamConfig struct {
	Stream       string
	Group        string
	Consumer     string
	DeadLetter   string
	BlockTimeout time.Duration
}

// RedisStreamQueue implements Queue using Redis Streams and consumer groups.
type RedisStreamQueue struct {
	client *redis.Client
	cfg    RedisStreamConfig
}

// NewRedisStreamQueue creates a RedisStreamQueue and ensures the consumer group exists.
func NewRedisStreamQueue(ctx context.Context, client *redis.Client, cfg RedisStreamConfig) (*RedisStreamQueue, error) {
	if client == nil {
		return nil, errors.New("redis client must not be nil")
	}
	if cfg.Stream == "" {
		cfg.Stream = "events:stream"
	}
	if cfg.Group == "" {
		cfg.Group = "ecommerce-workers"
	}
	if cfg.Consumer == "" {
		cfg.Consumer = "worker-" + uuid.NewString()
	}
	if cfg.DeadLetter == "" {
		cfg.DeadLetter = cfg.Stream + ":dlq"
	}
	if cfg.BlockTimeout <= 0 {
		cfg.BlockTimeout = defaultBlockTime
	}

	err := client.XGroupCreateMkStream(ctx, cfg.Stream, cfg.Group, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return nil, fmt.Errorf("failed to create redis stream consumer group: %w", err)
	}

	return &RedisStreamQueue{
		client: client,
		cfg:    cfg,
	}, nil
}

// Enqueue publishes a new event to the Redis stream.
func (q *RedisStreamQueue) Enqueue(ctx context.Context, eventType EventType, payload any, maxAttempts int) (*Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event payload: %w", err)
	}
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	ev := &Event{
		ID:          uuid.NewString(),
		Type:        eventType,
		Payload:     raw,
		Attempts:    0,
		MaxAttempts: maxAttempts,
		CreatedAt:   time.Now().UTC(),
	}

	return q.addEvent(ctx, q.cfg.Stream, ev)
}

func (q *RedisStreamQueue) addEvent(ctx context.Context, stream string, ev *Event) (*Event, error) {
	data, err := json.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event envelope: %w", err)
	}

	streamID, err := q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: map[string]any{
			"event": string(data),
		},
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to XADD event to stream %s: %w", stream, err)
	}

	ev.StreamID = streamID
	return ev, nil
}

// Consume reads up to count pending/new events from the consumer group.
func (q *RedisStreamQueue) Consume(ctx context.Context, count int64) ([]*Event, error) {
	if count <= 0 {
		count = defaultBatchSize
	}

	streams, err := q.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    q.cfg.Group,
		Consumer: q.cfg.Consumer,
		Streams:  []string{q.cfg.Stream, ">"},
		Count:    count,
		Block:    q.cfg.BlockTimeout,
	}).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to XREADGROUP from stream %s: %w", q.cfg.Stream, err)
	}

	var events []*Event
	for _, s := range streams {
		for _, msg := range s.Messages {
			ev, parseErr := parseStreamMessage(msg)
			if parseErr != nil {
				slog.Warn("Skipping malformed stream message", slog.String("stream_id", msg.ID), slog.String("error", parseErr.Error()))
				if ackErr := q.Ack(ctx, msg.ID); ackErr != nil {
					slog.Warn("Failed to ack malformed stream message", slog.String("stream_id", msg.ID), slog.String("error", ackErr.Error()))
				}
				continue
			}
			events = append(events, ev)
		}
	}

	return events, nil
}

func parseStreamMessage(msg redis.XMessage) (*Event, error) {
	raw, ok := msg.Values["event"].(string)
	if !ok {
		return nil, errors.New("missing or non-string event field")
	}

	var ev Event
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		return nil, fmt.Errorf("failed to unmarshal event: %w", err)
	}
	ev.StreamID = msg.ID
	return &ev, nil
}

// Ack acknowledges successful processing of a stream message.
func (q *RedisStreamQueue) Ack(ctx context.Context, streamID string) error {
	if err := q.client.XAck(ctx, q.cfg.Stream, q.cfg.Group, streamID).Err(); err != nil {
		return fmt.Errorf("failed to XACK message %s: %w", streamID, err)
	}
	return nil
}

// RetryOrDeadLetter re-enqueues an event with incremented attempt count, or moves it to the DLQ.
func (q *RedisStreamQueue) RetryOrDeadLetter(ctx context.Context, ev *Event, cause error) error {
	if ev == nil {
		return errors.New("event must not be nil")
	}

	ev.Attempts++
	targetStream := q.cfg.Stream
	if ev.Attempts >= ev.MaxAttempts {
		targetStream = q.cfg.DeadLetter
		slog.Warn("Moving event to dead-letter stream",
			slog.String("event_id", ev.ID),
			slog.String("type", string(ev.Type)),
			slog.Int("attempts", ev.Attempts),
			slog.String("error", causeString(cause)),
		)
	}

	if ev.StreamID != "" {
		if err := q.Ack(ctx, ev.StreamID); err != nil {
			return err
		}
	}

	_, err := q.addEvent(ctx, targetStream, ev)
	return err
}

// DeadLetterLen returns the number of events currently in the dead-letter stream.
func (q *RedisStreamQueue) DeadLetterLen(ctx context.Context) (int64, error) {
	n, err := q.client.XLen(ctx, q.cfg.DeadLetter).Result()
	if err != nil {
		return 0, fmt.Errorf("failed to query dead-letter stream length: %w", err)
	}
	return n, nil
}

// Close is a no-op since the underlying Redis client lifecycle is managed externally.
func (q *RedisStreamQueue) Close() error {
	return nil
}

func causeString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
