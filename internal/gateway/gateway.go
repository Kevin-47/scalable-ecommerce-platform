// Package gateway provides optional internal RPC-style service endpoints for multi-region & microservice communication.
// Author: kevingeorge
package gateway

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"time"

	apperrors "github.com/Kevin-47/scalable-ecommerce-platform/internal/errors"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/inventory"
	service "github.com/Kevin-47/scalable-ecommerce-platform/internal/services"
	apputils "github.com/Kevin-47/scalable-ecommerce-platform/internal/utils"
	"github.com/Kevin-47/scalable-ecommerce-platform/internal/utils/response"
	"github.com/google/uuid"
)

const serviceTokenHeader = "X-Service-Token"

// Gateway exposes internal service-to-service RPC endpoints over HTTP/JSON.
type Gateway struct {
	region         string
	serviceToken   string
	productService service.ProductService
	orderService   service.OrderService
	inventorySvc   *inventory.Service
}

// ReserveRequest is the internal RPC payload for reserving stock.
type ReserveRequest struct {
	OrderID    uuid.UUID `json:"order_id"`
	ProductID  uuid.UUID `json:"product_id"`
	Quantity   int       `json:"quantity"`
	TTLSeconds int64     `json:"ttl_seconds"`
}

// New constructs an internal service Gateway.
func New(region, serviceToken string, productSvc service.ProductService, orderSvc service.OrderService, inventorySvc *inventory.Service) *Gateway {
	if region == "" {
		region = "us-east-1"
	}
	return &Gateway{
		region:         region,
		serviceToken:   serviceToken,
		productService: productSvc,
		orderService:   orderSvc,
		inventorySvc:   inventorySvc,
	}
}

// Handler returns an http.Handler with all internal gateway routes registered.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/v1/products/{id}", g.requireServiceAuth(g.getProduct))
	mux.HandleFunc("GET /internal/v1/orders/{id}", g.requireServiceAuth(g.getOrder))
	mux.HandleFunc("POST /internal/v1/inventory/reserve", g.requireServiceAuth(g.reserveInventory))
	return mux
}

func (g *Gateway) requireServiceAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Region", g.region)
		if g.serviceToken != "" {
			got := r.Header.Get(serviceTokenHeader)
			if subtle.ConstantTimeCompare([]byte(got), []byte(g.serviceToken)) != 1 {
				response.Error(w, apperrors.UnauthorizedError("Invalid internal service token"))
				return
			}
		}
		next(w, r)
	}
}

func (g *Gateway) getProduct(w http.ResponseWriter, r *http.Request) {
	if g.productService == nil {
		response.Error(w, apperrors.InternalError("Product service unavailable"))
		return
	}
	id, err := apputils.ParseID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	product, err := g.productService.GetProductByID(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Success(w, http.StatusOK, product)
}

func (g *Gateway) getOrder(w http.ResponseWriter, r *http.Request) {
	if g.orderService == nil {
		response.Error(w, apperrors.InternalError("Order service unavailable"))
		return
	}
	id, err := apputils.ParseID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := g.orderService.GetOrderByID(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Success(w, http.StatusOK, order)
}

func (g *Gateway) reserveInventory(w http.ResponseWriter, r *http.Request) {
	if g.inventorySvc == nil {
		response.Error(w, apperrors.InternalError("Inventory service unavailable"))
		return
	}
	var req ReserveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperrors.BadRequestError("Invalid JSON request body"))
		return
	}
	if req.OrderID == uuid.Nil || req.ProductID == uuid.Nil || req.Quantity <= 0 {
		response.Error(w, apperrors.ValidationError("order_id, product_id, and positive quantity are required"))
		return
	}

	ttl := time.Duration(req.TTLSeconds) * time.Second
	res, err := g.inventorySvc.Reserve(r.Context(), req.OrderID, req.ProductID, req.Quantity, ttl)
	if err != nil {
		response.Error(w, apperrors.BadRequestError(err.Error()))
		return
	}
	response.Success(w, http.StatusCreated, res)
}
