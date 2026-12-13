// Package dbrouter provides multi-region primary/read-replica SQL connection routing.
// Author: kevingeorge
package dbrouter

import (
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
)

// ReplicaEntry represents a regional read-replica database handle and its health status.
type ReplicaEntry struct {
	Region  string
	DB      *sql.DB
	healthy atomic.Bool
}

// Router routes write queries to the primary DB and read queries across healthy replicas.
type Router struct {
	region   string
	primary  *sql.DB
	replicas []*ReplicaEntry
	counter  atomic.Uint64
	mu       sync.RWMutex
}

// New constructs a Router with a primary DB, regional label, and optional read replicas.
func New(region string, primary *sql.DB, replicas ...*ReplicaEntry) (*Router, error) {
	if primary == nil {
		return nil, errors.New("primary database must not be nil")
	}
	if region == "" {
		region = "us-east-1"
	}

	entries := make([]*ReplicaEntry, 0, len(replicas))
	for _, r := range replicas {
		if r == nil || r.DB == nil {
			continue
		}
		r.healthy.Store(true)
		entries = append(entries, r)
	}

	return &Router{
		region:   region,
		primary:  primary,
		replicas: entries,
	}, nil
}

// Region returns the local deployment region for this router.
func (r *Router) Region() string {
	return r.region
}

// Primary returns the primary read-write database handle.
func (r *Router) Primary() *sql.DB {
	return r.primary
}

// Replica returns a healthy read-replica DB using round-robin selection,
// falling back to Primary() if no healthy replicas are available.
func (r *Router) Replica() *sql.DB {
	r.mu.RLock()
	defer r.mu.RUnlock()

	n := len(r.replicas)
	if n == 0 {
		return r.primary
	}

	start := r.counter.Add(1) - 1
	for i := range n {
		idx := (int(start) + i) % n
		if r.replicas[idx].healthy.Load() {
			return r.replicas[idx].DB
		}
	}

	return r.primary
}

// SetReplicaHealth marks a replica at index as healthy or unhealthy.
func (r *Router) SetReplicaHealth(index int, healthy bool) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if index < 0 || index >= len(r.replicas) {
		return false
	}
	r.replicas[index].healthy.Store(healthy)
	return true
}

// ReplicaCount returns the number of configured replicas.
func (r *Router) ReplicaCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.replicas)
}
