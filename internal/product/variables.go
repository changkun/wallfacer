// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
)

const (
	// Prefix begins the names of the variables that are of the program alone.
	Prefix = "NEUTRON_"
	// OldPrefix is what it was up to v0.8.0.
	OldPrefix = "WALLFACER_"
)

// Variable returns the present name of a variable or a setting that had name up to v0.8.0. Any
// other name comes back as it is.
func Variable(name string) string {
	if name == "WALLFACERD_ADDR" {
		return "NEUTRON_WEB_ADDR"
	}
	if rest, old := strings.CutPrefix(name, OldPrefix); old {
		return Prefix + rest
	}
	return name
}

// OldVariable returns the name that a variable had up to v0.8.0. One that is not of the program
// has only the name that it has.
func OldVariable(name string) string {
	if rest, ours := strings.CutPrefix(name, Prefix); ours {
		return OldPrefix + rest
	}
	return name
}

// RenameVariables gives the variables of the environment that have an old name the present one,
// unless that is set as well, and returns the names that it has changed. It comes before
// anything reads a variable, and takes the old ones away: what keeps a secret from an agent goes
// by its name.
func RenameVariables() ([]string, error) {
	var renamed []string
	for _, variable := range os.Environ() {
		old, value, _ := strings.Cut(variable, "=")
		name := Variable(old)
		if name == old {
			continue
		}
		if _, set := os.LookupEnv(name); !set {
			if err := os.Setenv(name, value); err != nil {
				return nil, fmt.Errorf("give the variable %s its present name: %w", old, err)
			}
		}
		if err := os.Unsetenv(old); err != nil {
			return nil, fmt.Errorf("take the variable %s away: %w", old, err)
		}
		renamed = append(renamed, old+" is "+name)
	}
	slices.Sort(renamed)
	return renamed, nil
}

// SayRenamed logs what [RenameVariables] has returned, for whoever wants to set the present names.
func SayRenamed(log *slog.Logger, renamed []string) {
	if len(renamed) > 0 {
		log.Info("variables have a new name; the old one still counts where the new one is not set", "names", strings.Join(renamed, ", "))
	}
}
