// Package middleware provides HTTP middleware.
// Author: kevingeorge
package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/cache"
	appErrors "github.com/Kevin-47/scalable-ecommerce-platform/internal/errors"
	models "github.com/Kevin-47/scalable-ecommerce-platform/internal/models"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/utils/response"
)

const (
	// IdempotencyKeyHeader is the HTTP header used by clients to safely retry mutating requests.
	IdempotencyKeyHeader = "Idempotency-Key"
	maxIdempotencyKeyLen = 128
)

type idempotentResponse struct {
	StatusCode  int    `json:"status_code"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

type captureResponseWriter struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func (w *captureResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureResponseWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

// Idempotency caches 2xx responses for mutating requests carrying an Idempotency-Key header.
func Idempotency(c cache.Cache, ttl time.Duration) func(http.Handler) http.HandlerFunc {
	return func(next http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if c == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch) {
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get(IdempotencyKeyHeader)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			if len(key) > maxIdempotencyKeyLen {
				response.Error(w, appErrors.BadRequestError("Idempotency-Key header exceeds maximum length of 128 characters"))
				return
			}

			logger := LoggerFromContext(r.Context())
			scope := "anonymous"
			if claims, ok := r.Context().Value(UserContextKey).(*models.Claims); ok && claims != nil {
				scope = claims.UserID.String()
			}

			cacheKey := cache.Key("idempotency", scope+":"+r.Method+":"+r.URL.Path+":"+key)

			var cached idempotentResponse
			found, err := c.Get(r.Context(), cacheKey, &cached)
			if err != nil {
				logger.Warn("Failed to read idempotency cache", slog.String("error", err.Error()))
			} else if found {
				if cached.ContentType != "" {
					w.Header().Set("Content-Type", cached.ContentType)
				}
				w.Header().Set("X-Idempotency-Replayed", "true")
				w.WriteHeader(cached.StatusCode)
				if _, writeErr := w.Write(cached.Body); writeErr != nil {
					logger.Warn("Failed to write replayed idempotent response", slog.String("error", writeErr.Error()))
				}
				return
			}

			recorder := &captureResponseWriter{
				ResponseWriter: w,
				statusCode:     http.StatusOK,
			}
			next.ServeHTTP(recorder, r)

			if recorder.statusCode >= http.StatusOK && recorder.statusCode < http.StatusMultipleChoices {
				entry := idempotentResponse{
					StatusCode:  recorder.statusCode,
					ContentType: recorder.Header().Get("Content-Type"),
					Body:        recorder.body.Bytes(),
				}
				if setErr := c.Set(r.Context(), cacheKey, entry, ttl); setErr != nil {
					logger.Warn("Failed to store idempotency cache entry", slog.String("error", setErr.Error()))
				}
			}
		}
	}
}
