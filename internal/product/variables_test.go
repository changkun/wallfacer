// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product_test

import (
	"os"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/product"
)

func TestRenameVariables(t *testing.T) {
	for name, value := range map[string]string{
		"WALLFACER_MODEL": "opus", "WALLFACERD_ADDR": ":9000",
		"WALLFACER_HOME": "/old", "NEUTRON_HOME": "/new",
		"WALLFACER_BACKUP_DIR": "/safe", "NEUTRON_BACKUP_DIR": "",
		"MY_WALLFACER_MODEL": "mine",
	} {
		t.Setenv(name, value)
	}
	for _, name := range []string{"NEUTRON_MODEL", "NEUTRON_WEB_ADDR"} {
		t.Setenv(name, "") // so that the test puts it back
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}

	renamed, err := product.RenameVariables()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"WALLFACERD_ADDR is NEUTRON_WEB_ADDR", "WALLFACER_BACKUP_DIR is NEUTRON_BACKUP_DIR",
		"WALLFACER_HOME is NEUTRON_HOME", "WALLFACER_MODEL is NEUTRON_MODEL",
	}; !slices.Equal(renamed, want) {
		t.Errorf("renamed %q, want %q", renamed, want)
	}
	for name, want := range map[string]string{
		"NEUTRON_MODEL": "opus", "NEUTRON_WEB_ADDR": ":9000", "NEUTRON_HOME": "/new", "NEUTRON_BACKUP_DIR": "", "MY_WALLFACER_MODEL": "mine",
	} {
		if value := os.Getenv(name); value != want {
			t.Errorf("%s is %q, want %q", name, value, want)
		}
	}
	for _, name := range []string{"WALLFACER_MODEL", "WALLFACERD_ADDR", "WALLFACER_HOME", "WALLFACER_BACKUP_DIR"} {
		if _, set := os.LookupEnv(name); set {
			t.Errorf("%s is still there", name)
		}
	}
	if again, err := product.RenameVariables(); err != nil || len(again) > 0 {
		t.Errorf("a second time renames %q, %v", again, err)
	}
}
