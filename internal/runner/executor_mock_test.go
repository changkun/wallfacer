// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"sync"

	"latere.ai/x/wallfacer/internal/executor"
)

// LaunchResponse holds the pre-configured response for a single Launch invocation.
type LaunchResponse struct {
	Stdout []byte
	Stderr []byte
	Err    error
	// Panic, when true, causes Launch to panic instead of returning a response.
	Panic bool
}

// MockSandboxBackend implements SandboxBackend for tests. It pops pre-configured
// LaunchResponse entries from a queue and records all Launch calls so tests
// can assert on what each agent was asked.
type MockSandboxBackend struct {
	mu        sync.Mutex
	responses []LaunchResponse
	calls     []executor.Spec
}

// Launch pops the next response and returns a mockSandboxHandle that yields it.
func (m *MockSandboxBackend) Launch(_ context.Context, spec executor.Spec) (executor.Handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls = append(m.calls, spec)

	if len(m.responses) == 0 {
		return nil, fmt.Errorf("mock: no more responses queued")
	}

	resp := m.responses[0]
	m.responses = m.responses[1:]

	if resp.Panic {
		panic("MockSandboxBackend: simulated panic")
	}

	h := &mockSandboxHandle{
		name:     spec.Name,
		stdout:   io.NopCloser(bytes.NewReader(resp.Stdout)),
		stderr:   io.NopCloser(bytes.NewReader(resp.Stderr)),
		exitCode: 0,
		parent:   m,
	}
	if resp.Err != nil {
		h.exitCode = 1
		h.waitErr = resp.Err
	}
	return h, nil
}

// List returns an empty agent list.
func (m *MockSandboxBackend) List(_ context.Context) ([]executor.Process, error) {
	return nil, nil
}

// launched returns what was launched so far.
func (m *MockSandboxBackend) launched() []executor.Spec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

// mockSandboxHandle is the handle returned by MockSandboxBackend.Launch.
type mockSandboxHandle struct {
	name     string
	stdout   io.ReadCloser
	stderr   io.ReadCloser
	exitCode int
	waitErr  error
	parent   *MockSandboxBackend
}

func (h *mockSandboxHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *mockSandboxHandle) Stderr() io.ReadCloser { return h.stderr }
func (h *mockSandboxHandle) Wait() (int, error)    { return h.exitCode, h.waitErr }
func (h *mockSandboxHandle) Kill() error           { return nil }
func (h *mockSandboxHandle) Name() string          { return h.name }
