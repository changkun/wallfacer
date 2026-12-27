// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"maps"
	"slices"
	"sync"
)

// Sender is the send side of a live instance connection.
type Sender interface {
	Send(v any) error
}

// Instance is one live connection in the registry. Principal is the validated
// JWT identity (never taken from the manifest body); Manifest is the latest
// registration the instance sent; Conn is the live send handle.
type Instance struct {
	Principal Principal
	Manifest  Manifest
	Conn      Sender

	generation uint64
}

// ID returns the instance's stable, persisted id (the registry key).
func (i Instance) ID() string { return i.Manifest.InstanceID }

// Registration identifies the exact registry entry created by Join. It lets the
// connection that joined later leave only its own generation, not a replacement
// connection that reused the same persisted instance id.
type Registration struct {
	InstanceID string
	generation uint64
}

// Registry holds the instances connected to this process. It lives in memory and
// fills again as instances reconnect. An instance connected to another process would
// not be in it and get nothing that is sent through it, so one process at a time may
// serve an org.
type Registry struct {
	mu         sync.RWMutex
	byInstance map[string]Instance // instance_id -> instance
	nextGen    uint64
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byInstance: make(map[string]Instance)}
}

// Join registers an instance. A connection whose instance_id already has a
// (stale) entry replaces it rather than adding a second, so a restart that
// reconnects before the prior socket times out does not briefly show two
// instances.
func (r *Registry) Join(inst Instance) Registration {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := inst.ID()
	r.nextGen++
	inst.generation = r.nextGen
	r.byInstance[id] = inst
	return Registration{InstanceID: id, generation: inst.generation}
}

// UpdateManifest replaces the manifest of an entry. It changes nothing once another
// connection has taken the id: the id comes from the instance, so that connection can be
// somebody else's, who may not read the same.
func (r *Registry) UpdateManifest(reg Registration, m Manifest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.byInstance[reg.InstanceID]
	if !ok || inst.generation != reg.generation {
		return
	}
	inst.Manifest = m
	r.byInstance[reg.InstanceID] = inst
}

// LeaveRegistration removes an instance (socket close or liveness timeout), but
// only if the current registry entry still matches the generation returned by
// Join. Stale sockets that were replaced by a reconnect become no-ops, as does
// an unknown instance id.
func (r *Registry) LeaveRegistration(reg Registration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.byInstance[reg.InstanceID]
	if !ok || inst.generation != reg.generation {
		return
	}
	delete(r.byInstance, reg.InstanceID)
}

// All returns the instances, of every tenant.
func (r *Registry) All() []Instance {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Collect(maps.Values(r.byInstance))
}

// InstancesForRemote returns the instances, of every tenant, whose person can read the
// repository with this key (canonical git remote URL).
func (r *Registry) InstancesForRemote(remote string) []Instance {
	return slices.DeleteFunc(r.All(), func(inst Instance) bool { return !slices.Contains(inst.Manifest.Readable(), remote) })
}
