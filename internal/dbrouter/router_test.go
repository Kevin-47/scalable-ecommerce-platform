// Package dbrouter provides multi-region primary/read-replica SQL connection routing tests.
// Author: kevingeorge
package dbrouter_test

import (
	"database/sql"
	"testing"

	"github.com/Kevin-47/scalable-ecommerce-platform/internal/dbrouter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouter_RoundRobinAndFailover(t *testing.T) {
	t.Parallel()

	primary := &sql.DB{}
	rep1 := &sql.DB{}
	rep2 := &sql.DB{}

	router, err := dbrouter.New("eu-west-1", primary,
		&dbrouter.ReplicaEntry{Region: "eu-west-1a", DB: rep1},
		&dbrouter.ReplicaEntry{Region: "eu-west-1b", DB: rep2},
	)
	require.NoError(t, err)
	assert.Equal(t, "eu-west-1", router.Region())
	assert.Same(t, primary, router.Primary())
	assert.Equal(t, 2, router.ReplicaCount())

	// Round-robin between rep1 and rep2
	assert.Same(t, rep1, router.Replica())
	assert.Same(t, rep2, router.Replica())
	assert.Same(t, rep1, router.Replica())

	// Mark rep2 unhealthy -> always routes to rep1
	require.True(t, router.SetReplicaHealth(1, false))
	assert.Same(t, rep1, router.Replica())
	assert.Same(t, rep1, router.Replica())

	// Mark rep1 unhealthy -> falls back to primary
	require.True(t, router.SetReplicaHealth(0, false))
	assert.Same(t, primary, router.Replica())

	// Recover rep2 -> routes to rep2
	require.True(t, router.SetReplicaHealth(1, true))
	assert.Same(t, rep2, router.Replica())
}

func TestRouter_NilPrimaryRejected(t *testing.T) {
	t.Parallel()
	_, err := dbrouter.New("us-east-1", nil)
	assert.Error(t, err)
}
