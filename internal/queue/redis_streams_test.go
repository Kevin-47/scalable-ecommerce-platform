// Package queue provides asynchronous event queuing tests.
// Author: kevingeorge
package queue_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/queue"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupQueue(t *testing.T) *queue.RedisStreamQueue {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		assert.NoError(t, client.Close())
	})

	q, err := queue.NewRedisStreamQueue(t.Context(), client, queue.RedisStreamConfig{
		Stream:       "test:events",
		Group:        "test-group",
		Consumer:     "test-consumer",
		BlockTimeout: 20 * time.Millisecond,
	})
	require.NoError(t, err)
	return q
}

func TestRedisStreamQueue_EnqueueConsumeAndAck(t *testing.T) {
	t.Parallel()
	q := setupQueue(t)
	pool := queue.NewWorkerPool(q)

	var got queue.EmailPayload
	pool.Register(queue.EventEmailNotification, func(_ context.Context, ev *queue.Event) error {
		assert.Equal(t, queue.EventEmailNotification, ev.Type)
		got.To = "buyer@example.com"
		return nil
	})

	ev, err := q.Enqueue(t.Context(), queue.EventEmailNotification, queue.EmailPayload{
		To:      "buyer@example.com",
		Subject: "Order confirmed",
		Body:    "Thanks for your purchase!",
	}, 3)
	require.NoError(t, err)
	assert.NotEmpty(t, ev.StreamID)

	processed, err := pool.ProcessOnce(t.Context(), 10)
	require.NoError(t, err)
	assert.Equal(t, 1, processed)
	assert.Equal(t, "buyer@example.com", got.To)

	dlqLen, err := q.DeadLetterLen(t.Context())
	require.NoError(t, err)
	assert.Zero(t, dlqLen)
}

func TestRedisStreamQueue_RetryAndDeadLetter(t *testing.T) {
	t.Parallel()
	q := setupQueue(t)
	pool := queue.NewWorkerPool(q)

	calls := 0
	pool.Register(queue.EventWebhookRetry, func(_ context.Context, _ *queue.Event) error {
		calls++
		return errors.New("downstream timeout")
	})

	_, err := q.Enqueue(t.Context(), queue.EventWebhookRetry, queue.WebhookRetryPayload{
		TargetURL: "https://example.com/hook",
		EventName: "payment.succeeded",
	}, 2)
	require.NoError(t, err)

	// Attempt 1 -> re-enqueued
	processed, err := pool.ProcessOnce(t.Context(), 10)
	require.NoError(t, err)
	assert.Zero(t, processed)

	// Attempt 2 -> moved to dead-letter stream
	processed, err = pool.ProcessOnce(t.Context(), 10)
	require.NoError(t, err)
	assert.Zero(t, processed)
	assert.Equal(t, 2, calls)

	dlqLen, err := q.DeadLetterLen(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(1), dlqLen)
}
