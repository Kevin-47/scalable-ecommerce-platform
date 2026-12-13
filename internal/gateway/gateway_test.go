// Package gateway provides internal service gateway tests.
// Author: kevingeorge
package gateway_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/gateway"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/inventory"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/models"
	serviceMocks "github.com/Kevin-47/scalable-ecommerce-platform/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGateway_AuthAndRoutes(t *testing.T) {
	t.Parallel()

	productSvc := serviceMocks.NewMockProductService(t)
	orderSvc := serviceMocks.NewMockOrderService(t)
	invStore := inventory.NewMemoryReservationStore()
	invSvc := inventory.NewService(invStore, 3)

	gw := gateway.New("us-west-2", "internal-secret", productSvc, orderSvc, invSvc)
	handler := gw.Handler()

	t.Run("rejects missing service token", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/v1/products/"+uuid.NewString(), http.NoBody)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "us-west-2", rec.Header().Get("X-Region"))
	})

	t.Run("fetches product with valid service token", func(t *testing.T) {
		productID := uuid.New()
		productSvc.EXPECT().GetProductByID(mock.Anything, productID).Return(&models.Product{
			ID:   productID,
			Name: "Keyboard",
		}, nil)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/v1/products/"+productID.String(), http.NoBody)
		req.Header.Set("X-Service-Token", "internal-secret")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "Keyboard")
	})

	t.Run("reserves inventory via internal endpoint", func(t *testing.T) {
		productID := uuid.New()
		orderID := uuid.New()
		_, err := invStore.SetStock(t.Context(), productID, 10)
		require.NoError(t, err)

		body, err := json.Marshal(gateway.ReserveRequest{
			OrderID:    orderID,
			ProductID:  productID,
			Quantity:   2,
			TTLSeconds: int64((5 * time.Minute).Seconds()),
		})
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/v1/inventory/reserve", bytes.NewReader(body))
		req.Header.Set("X-Service-Token", "internal-secret")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusCreated, rec.Code)
	})
}
