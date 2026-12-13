// Package inventory provides optimistic-locking stock reservation tests.
// Author: kevingeorge
package inventory_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/inventory"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReservationLifecycle(t *testing.T) {
	t.Parallel()
	store := inventory.NewMemoryReservationStore()
	svc := inventory.NewService(store, 5)
	productID := uuid.New()

	_, err := store.SetStock(t.Context(), productID, 10)
	require.NoError(t, err)

	// Reserve 4 units
	res, err := svc.Reserve(t.Context(), uuid.New(), productID, 4, time.Minute)
	require.NoError(t, err)
	assert.Equal(t, inventory.StatusReserved, res.Status)

	stock, err := store.GetStock(t.Context(), productID)
	require.NoError(t, err)
	assert.Equal(t, 6, stock.Available)
	assert.Equal(t, 4, stock.Reserved)

	// Confirm reservation
	confirmed, err := svc.Confirm(t.Context(), res.ID)
	require.NoError(t, err)
	assert.Equal(t, inventory.StatusConfirmed, confirmed.Status)

	// Cannot release an already confirmed reservation
	_, err = svc.Release(t.Context(), res.ID)
	assert.ErrorIs(t, err, inventory.ErrInvalidTransition)

	// Reserve 3 more, then release
	res2, err := svc.Reserve(t.Context(), uuid.New(), productID, 3, time.Minute)
	require.NoError(t, err)
	released, err := svc.Release(t.Context(), res2.ID)
	require.NoError(t, err)
	assert.Equal(t, inventory.StatusReleased, released.Status)

	stock, err = store.GetStock(t.Context(), productID)
	require.NoError(t, err)
	assert.Equal(t, 6, stock.Available)
	assert.Equal(t, 0, stock.Reserved)
}

func TestReservation_ConcurrentOptimisticLocking(t *testing.T) {
	t.Parallel()
	store := inventory.NewMemoryReservationStore()
	svc := inventory.NewService(store, 10)
	productID := uuid.New()

	_, err := store.SetStock(t.Context(), productID, 5)
	require.NoError(t, err)

	const workers = 10
	var wg sync.WaitGroup
	var succeeded atomic.Int32
	var insufficient atomic.Int32

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, reserveErr := svc.Reserve(t.Context(), uuid.New(), productID, 1, time.Minute)
			if reserveErr == nil {
				succeeded.Add(1)
				return
			}
			if errors.Is(reserveErr, inventory.ErrInsufficientStock) {
				insufficient.Add(1)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(5), succeeded.Load())
	assert.Equal(t, int32(5), insufficient.Load())

	stock, err := store.GetStock(t.Context(), productID)
	require.NoError(t, err)
	assert.Equal(t, 0, stock.Available)
	assert.Equal(t, 5, stock.Reserved)
}

func TestReservation_ExpireStale(t *testing.T) {
	t.Parallel()
	store := inventory.NewMemoryReservationStore()
	svc := inventory.NewService(store, 3)
	productID := uuid.New()

	_, err := store.SetStock(t.Context(), productID, 5)
	require.NoError(t, err)

	_, err = svc.Reserve(t.Context(), uuid.New(), productID, 2, 10*time.Millisecond)
	require.NoError(t, err)

	expired, err := svc.ExpireStale(t.Context(), time.Now().UTC().Add(time.Second))
	require.NoError(t, err)
	assert.Equal(t, 1, expired)

	stock, err := store.GetStock(t.Context(), productID)
	require.NoError(t, err)
	assert.Equal(t, 5, stock.Available)
	assert.Equal(t, 0, stock.Reserved)
}
