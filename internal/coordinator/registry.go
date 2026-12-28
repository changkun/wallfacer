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

	connection uint64 // the number that the registry gave it, or 0
}

// ID returns what the instance calls itself, for the log. Two that are connected can say the
// same: a person has copied the folder with the settings to another computer, or somebody
// sends the ID of a colleague.
func (i Instance) ID() string { return i.Manifest.InstanceID }

// Registry holds the instances connected to this process, by their connection. It lives in
// memory and fills again as instances reconnect. An instance connected to another process
// would not be in it and get nothing that is sent through it, so one process at a time may
// serve an org.
type Registry struct {
	mu        sync.RWMutex
	connected map[uint64]Instance // by the number of the connection
	last      uint64              // the highest number that was given
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{connected: make(map[uint64]Instance)}
}

// Join registers a connection and returns it with its number. A computer that connects again
// before its old connection has ended is there twice until then, and what goes to the old one
// is lost. That connection is not closed: of two computers with the same ID, each would end
// the connection of the other for good.
func (r *Registry) Join(inst Instance) Instance {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last++
	inst.connection = r.last
	r.connected[inst.connection] = inst
	return inst
}

// UpdateManifest takes the manifest of an instance that has joined, and does nothing for
// one that has left.
func (r *Registry) UpdateManifest(inst Instance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.connected[inst.connection]; ok {
		r.connected[inst.connection] = inst
	}
}

// Leave removes a connection that has ended.
func (r *Registry) Leave(inst Instance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.connected, inst.connection)
}

// All returns the instances, of every tenant.
func (r *Registry) All() []Instance {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Collect(maps.Values(r.connected))
}

// InstancesForRemote returns the instances, of every tenant, whose person can read the
// repository with this key (canonical git remote URL).
func (r *Registry) InstancesForRemote(remote string) []Instance {
	return slices.DeleteFunc(r.All(), func(inst Instance) bool { return !slices.Contains(inst.Manifest.Readable(), remote) })
}
