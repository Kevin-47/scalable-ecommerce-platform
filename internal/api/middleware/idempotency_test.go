// Package middleware provides HTTP middleware tests.
// Author: kevingeorge
package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/api/middleware"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/cache"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/config"
	models "github.com/Kevin-47/scalable-ecommerce-platform/internal/models"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRedisCache(t *testing.T) cache.Cache {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		assert.NoError(t, client.Close())
	})
	return cache.NewRedisCache(client, &config.CacheConfig{DefaultTTL: time.Minute})
}

func TestIdempotencyMiddleware(t *testing.T) {
	t.Parallel()
	c := setupTestRedisCache(t)
	mw := middleware.Idempotency(c, 5*time.Minute)

	t.Run("passes through when Idempotency-Key is absent", func(t *testing.T) {
		calls := 0
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++
			w.WriteHeader(http.StatusCreated)
			_, err := w.Write([]byte(`{"ok":true}`))
			assert.NoError(t, err)
		}))

		for range 2 {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/orders", http.NoBody)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusCreated, rec.Code)
		}
		assert.Equal(t, 2, calls)
	})

	t.Run("replays cached 2xx response for duplicate Idempotency-Key", func(t *testing.T) {
		calls := 0
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, err := w.Write([]byte(`{"id":"order-123"}`))
			assert.NoError(t, err)
		}))

		userID := uuid.New()
		makeReq := func() *http.Request {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/orders", http.NoBody)
			req.Header.Set(middleware.IdempotencyKeyHeader, "idem-key-1")
			ctx := context.WithValue(req.Context(), middleware.UserContextKey, &models.Claims{UserID: userID})
			return req.WithContext(ctx)
		}

		rec1 := httptest.NewRecorder()
		handler.ServeHTTP(rec1, makeReq())
		require.Equal(t, http.StatusCreated, rec1.Code)
		assert.Empty(t, rec1.Header().Get("X-Idempotency-Replayed"))
		assert.Equal(t, `{"id":"order-123"}`, rec1.Body.String())

		rec2 := httptest.NewRecorder()
		handler.ServeHTTP(rec2, makeReq())
		require.Equal(t, http.StatusCreated, rec2.Code)
		assert.Equal(t, "true", rec2.Header().Get("X-Idempotency-Replayed"))
		assert.Equal(t, "application/json", rec2.Header().Get("Content-Type"))
		assert.Equal(t, `{"id":"order-123"}`, rec2.Body.String())
		assert.Equal(t, 1, calls)
	})

	t.Run("rejects overly long Idempotency-Key", func(t *testing.T) {
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/orders", http.NoBody)
		req.Header.Set(middleware.IdempotencyKeyHeader, strings.Repeat("a", 129))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}
