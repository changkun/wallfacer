// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"sync"

	"latere.ai/x/wallfacer/internal/flow"
)

// flowRegistry returns the merged built-in + user-authored flow
// registry. Prefers the runner's registry when a runner is wired so
// the console sees exactly the same catalog the dispatcher executes
// against. Tests without a runner fall back to a built-in-only
// singleton.
var (
	flowRegOnce sync.Once
	flowReg     *flow.Registry
)

// FlowsRegistry returns the workflows of the runner, or only the built-in ones without a
// runner that has any.
func (a *App) FlowsRegistry() *flow.Registry {
	if a.Runner != nil {
		if reg := a.Runner.FlowsRegistry(); reg != nil {
			return reg
		}
	}
	return flowRegistry()
}

func flowRegistry() *flow.Registry {
	flowRegOnce.Do(func() {
		flowReg = flow.NewBuiltinRegistry()
	})
	return flowReg
}
