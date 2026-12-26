// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// TestGuardNoAgentCLIOnPath fails when an agent CLI resolves from PATH inside
// a test process set up by RunIsolated. Code under test that is built without
// an explicit binary path resolves the agent from PATH, and on a developer
// machine the real CLI can authenticate from the system credential store
// whatever HOME is, so a reachable CLI runs real prompts on the developer's
// account.
func TestGuardNoAgentCLIOnPath(t *testing.T) {
	if found := AgentCLIsOnPath(); len(found) > 0 {
		t.Fatalf("agent CLIs resolve from PATH inside the isolated test process, so code under test can launch them: %s", strings.Join(found, ", "))
	}
}

// The keyring of the system has the keys of whoever runs the tests, and asks them for a
// password. Without RunIsolated this finds that one, or none on a machine without a desktop.
func TestTheKeyringIsThatOfTheTests(t *testing.T) {
	const service, name = "wallfacer-testenv", "a key"
	if err := keyring.Set(service, name, "a value"); err != nil {
		t.Fatal(err)
	}
	keyring.MockInit()
	if value, err := keyring.Get(service, name); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("a keyring outside of the tests has %q, %v", value, err)
	}
}
