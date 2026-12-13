// Package inventory provides optimistic-locking stock reservations for checkout.
// Author: kevingeorge
package inventory

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ReservationStatus represents the lifecycle state of an inventory reservation.
type ReservationStatus string

const (
	StatusReserved  ReservationStatus = "reserved"
	StatusConfirmed ReservationStatus = "confirmed"
	StatusReleased  ReservationStatus = "released"
	StatusExpired   ReservationStatus = "expired"

	defaultOptimisticRetries = 5
	defaultReservationTTL    = 15 * time.Minute
)

var (
	// ErrInsufficientStock is returned when available stock is lower than requested quantity.
	ErrInsufficientStock = errors.New("insufficient available stock")
	// ErrVersionConflict is returned when an optimistic locking CAS check fails.
	ErrVersionConflict = errors.New("inventory version conflict")
	// ErrReservationNotFound is returned when a reservation ID does not exist.
	ErrReservationNotFound = errors.New("reservation not found")
	// ErrInvalidTransition is returned when a reservation state transition is invalid.
	ErrInvalidTransition = errors.New("invalid reservation status transition")
)

// StockRecord tracks available and reserved units for a product with an optimistic-locking Version.
type StockRecord struct {
	ProductID uuid.UUID `json:"product_id"`
	Available int       `json:"available"`
	Reserved  int       `json:"reserved"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Reservation represents a time-bounded hold on product stock during checkout.
type Reservation struct {
	ID        uuid.UUID         `json:"id"`
	OrderID   uuid.UUID         `json:"order_id"`
	ProductID uuid.UUID         `json:"product_id"`
	Quantity  int               `json:"quantity"`
	Status    ReservationStatus `json:"status"`
	ExpiresAt time.Time         `json:"expires_at"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// ReservationStore abstracts optimistic-locking persistence for stock and reservations.
type ReservationStore interface {
	GetStock(ctx context.Context, productID uuid.UUID) (*StockRecord, error)
	SetStock(ctx context.Context, productID uuid.UUID, available int) (*StockRecord, error)
	TryReserve(ctx context.Context, orderID, productID uuid.UUID, quantity int, expectedVersion int64, expiresAt time.Time) (*Reservation, error)
	GetReservation(ctx context.Context, reservationID uuid.UUID) (*Reservation, error)
	UpdateReservationStatus(ctx context.Context, reservationID uuid.UUID, fromStatus, toStatus ReservationStatus) (*Reservation, error)
	ExpireStale(ctx context.Context, now time.Time) (int, error)
}

// MemoryReservationStore is a thread-safe in-memory ReservationStore using version-checked CAS.
type MemoryReservationStore struct {
	mu           sync.Mutex
	stocks       map[uuid.UUID]*StockRecord
	reservations map[uuid.UUID]*Reservation
}

// NewMemoryReservationStore creates an empty MemoryReservationStore.
func NewMemoryReservationStore() *MemoryReservationStore {
	return &MemoryReservationStore{
		stocks:       make(map[uuid.UUID]*StockRecord),
		reservations: make(map[uuid.UUID]*Reservation),
	}
}

// GetStock returns a copy of the current StockRecord for a product.
func (s *MemoryReservationStore) GetStock(_ context.Context, productID uuid.UUID) (*StockRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.stocks[productID]
	if !ok {
		return nil, fmt.Errorf("product %s: %w", productID, ErrInsufficientStock)
	}
	copyRec := *rec
	return &copyRec, nil
}

// SetStock initializes or overwrites available stock for a product.
func (s *MemoryReservationStore) SetStock(_ context.Context, productID uuid.UUID, available int) (*StockRecord, error) {
	if available < 0 {
		return nil, errors.New("available stock cannot be negative")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	rec, ok := s.stocks[productID]
	if !ok {
		rec = &StockRecord{
			ProductID: productID,
			Available: available,
			Version:   1,
			UpdatedAt: now,
		}
		s.stocks[productID] = rec
	} else {
		rec.Available = available
		rec.Version++
		rec.UpdatedAt = now
	}
	copyRec := *rec
	return &copyRec, nil
}

// TryReserve attempts an optimistic-locked reservation if rec.Version == expectedVersion.
func (s *MemoryReservationStore) TryReserve(_ context.Context, orderID, productID uuid.UUID, quantity int, expectedVersion int64, expiresAt time.Time) (*Reservation, error) {
	if quantity <= 0 {
		return nil, errors.New("quantity must be positive")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.stocks[productID]
	if !ok || rec.Available < quantity {
		return nil, ErrInsufficientStock
	}
	if rec.Version != expectedVersion {
		return nil, ErrVersionConflict
	}

	now := time.Now().UTC()
	rec.Available -= quantity
	rec.Reserved += quantity
	rec.Version++
	rec.UpdatedAt = now

	res := &Reservation{
		ID:        uuid.New(),
		OrderID:   orderID,
		ProductID: productID,
		Quantity:  quantity,
		Status:    StatusReserved,
		ExpiresAt: expiresAt,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.reservations[res.ID] = res
	copyRes := *res
	return &copyRes, nil
}

// GetReservation fetches a reservation by ID.
func (s *MemoryReservationStore) GetReservation(_ context.Context, reservationID uuid.UUID) (*Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, ok := s.reservations[reservationID]
	if !ok {
		return nil, ErrReservationNotFound
	}
	copyRes := *res
	return &copyRes, nil
}

// UpdateReservationStatus transitions a reservation and updates stock counters atomically.
func (s *MemoryReservationStore) UpdateReservationStatus(_ context.Context, reservationID uuid.UUID, fromStatus, toStatus ReservationStatus) (*Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, ok := s.reservations[reservationID]
	if !ok {
		return nil, ErrReservationNotFound
	}
	if res.Status != fromStatus {
		return nil, ErrInvalidTransition
	}

	rec, ok := s.stocks[res.ProductID]
	if !ok {
		return nil, fmt.Errorf("stock record missing for product %s", res.ProductID)
	}

	now := time.Now().UTC()
	switch toStatus {
	case StatusConfirmed:
		rec.Reserved -= res.Quantity
	case StatusReleased, StatusExpired:
		rec.Reserved -= res.Quantity
		rec.Available += res.Quantity
	case StatusReserved:
		return nil, ErrInvalidTransition
	}
	rec.Version++
	rec.UpdatedAt = now

	res.Status = toStatus
	res.UpdatedAt = now
	copyRes := *res
	return &copyRes, nil
}

// ExpireStale releases all reserved entries whose ExpiresAt is before now.
func (s *MemoryReservationStore) ExpireStale(_ context.Context, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	expiredCount := 0
	for _, res := range s.reservations {
		if res.Status != StatusReserved || !res.ExpiresAt.Before(now) {
			continue
		}
		if rec, ok := s.stocks[res.ProductID]; ok {
			rec.Reserved -= res.Quantity
			rec.Available += res.Quantity
			rec.Version++
			rec.UpdatedAt = now
		}
		res.Status = StatusExpired
		res.UpdatedAt = now
		expiredCount++
	}
	return expiredCount, nil
}

// Service orchestrates optimistic-locking stock reservations with automatic conflict retries.
type Service struct {
	store      ReservationStore
	maxRetries int
}

// NewService constructs an inventory reservation Service.
func NewService(store ReservationStore, maxRetries int) *Service {
	if maxRetries <= 0 {
		maxRetries = defaultOptimisticRetries
	}
	return &Service{
		store:      store,
		maxRetries: maxRetries,
	}
}

// Reserve places a stock hold using optimistic locking, retrying on version conflicts.
func (s *Service) Reserve(ctx context.Context, orderID, productID uuid.UUID, quantity int, ttl time.Duration) (*Reservation, error) {
	if ttl <= 0 {
		ttl = defaultReservationTTL
	}
	expiresAt := time.Now().UTC().Add(ttl)

	var lastErr error
	for range s.maxRetries {
		stock, err := s.store.GetStock(ctx, productID)
		if err != nil {
			return nil, err
		}
		if stock.Available < quantity {
			return nil, ErrInsufficientStock
		}

		res, err := s.store.TryReserve(ctx, orderID, productID, quantity, stock.Version, expiresAt)
		if err == nil {
			return res, nil
		}
		if !errors.Is(err, ErrVersionConflict) {
			return nil, err
		}
		lastErr = err
	}

	return nil, fmt.Errorf("failed after %d optimistic lock retries: %w", s.maxRetries, lastErr)
}

// Confirm finalizes a reserved hold after payment succeeds.
func (s *Service) Confirm(ctx context.Context, reservationID uuid.UUID) (*Reservation, error) {
	return s.store.UpdateReservationStatus(ctx, reservationID, StatusReserved, StatusConfirmed)
}

// Release cancels a reserved hold and returns stock to available inventory.
func (s *Service) Release(ctx context.Context, reservationID uuid.UUID) (*Reservation, error) {
	return s.store.UpdateReservationStatus(ctx, reservationID, StatusReserved, StatusReleased)
}

// ExpireStale releases all expired holds.
func (s *Service) ExpireStale(ctx context.Context, now time.Time) (int, error) {
	return s.store.ExpireStale(ctx, now)
}
