// Package queue provides asynchronous event queuing and worker pools backed by Redis Streams.
// Author: kevingeorge
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/models"
	"github.com/Kevin-47/scalable-ecommerce-platform/pkg/sendgrid"
)

// HandlerFunc processes a single dequeued event.
type HandlerFunc func(ctx context.Context, event *Event) error

// WorkerPool consumes events from a Queue and dispatches them to registered handlers.
type WorkerPool struct {
	queue    Queue
	handlers map[EventType]HandlerFunc
	mu       sync.RWMutex
}

// NewWorkerPool constructs a WorkerPool for the provided Queue.
func NewWorkerPool(q Queue) *WorkerPool {
	return &WorkerPool{
		queue:    q,
		handlers: make(map[EventType]HandlerFunc),
	}
}

// Register binds a handler function to an EventType.
func (p *WorkerPool) Register(eventType EventType, handler HandlerFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handlers[eventType] = handler
}

// ProcessOnce consumes a batch of events and processes each one synchronously.
func (p *WorkerPool) ProcessOnce(ctx context.Context, count int64) (int, error) {
	events, err := p.queue.Consume(ctx, count)
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, ev := range events {
		if err := p.dispatch(ctx, ev); err != nil {
			slog.Warn("Event handler failed",
				slog.String("event_id", ev.ID),
				slog.String("type", string(ev.Type)),
				slog.String("error", err.Error()),
			)
			if retryErr := p.queue.RetryOrDeadLetter(ctx, ev, err); retryErr != nil {
				return processed, retryErr
			}
			continue
		}

		if err := p.queue.Ack(ctx, ev.StreamID); err != nil {
			return processed, err
		}
		processed++
	}

	return processed, nil
}

// Run continuously polls the queue until ctx is canceled.
func (p *WorkerPool) Run(ctx context.Context, batchSize int64) {
	for {
		if ctx.Err() != nil {
			return
		}
		if _, err := p.ProcessOnce(ctx, batchSize); err != nil && ctx.Err() == nil {
			slog.Error("Worker pool iteration failed", slog.String("error", err.Error()))
		}
	}
}

func (p *WorkerPool) dispatch(ctx context.Context, ev *Event) error {
	p.mu.RLock()
	handler, ok := p.handlers[ev.Type]
	p.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no handler registered for event type %q", ev.Type)
	}
	return handler(ctx, ev)
}

// NewEmailNotificationHandler returns a HandlerFunc that sends emails via SendGrid.
func NewEmailNotificationHandler(emailSvc sendgrid.EmailService) HandlerFunc {
	return func(ctx context.Context, ev *Event) error {
		if emailSvc == nil {
			return errors.New("email service must not be nil")
		}
		var payload EmailPayload
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return fmt.Errorf("invalid email notification payload: %w", err)
		}
		return emailSvc.Send(ctx, &models.EmailNotificationRequest{
			To:      payload.To,
			Subject: payload.Subject,
			Content: payload.Body,
		})
	}
}
