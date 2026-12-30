// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import "strings"

// NormalizeID returns the canonical lowercase ID, even for unknown values.
// Unknown values are lowercased rather than rejected so they can be stored
// as-is, keeping forward compatibility when new harnesses are added. The one that is
// stored as "cursor" is Grok Build, which had that name until December 2026.
func NormalizeID(value string) ID {
	id := ID(strings.ToLower(strings.TrimSpace(value)))
	if id == "cursor" {
		return Grok
	}
	return id
}

// UnmarshalText reads what was stored or sent, see [NormalizeID].
func (id *ID) UnmarshalText(text []byte) error {
	*id = NormalizeID(string(text))
	return nil
}

// ParseID parses value into a registered harness ID. Returns ("", false)
// when no harness with that ID is registered, matching conventional Parse
// semantics (zero value on failure).
func ParseID(value string) (ID, bool) {
	id := NormalizeID(value)
	if _, ok := Lookup(id); ok {
		return id, true
	}
	return "", false
}

// IsValid reports whether id names a registered harness.
func (id ID) IsValid() bool {
	_, ok := Lookup(id)
	return ok
}

// OrDefault returns id if it names a registered harness, otherwise Default().
func (id ID) OrDefault() ID {
	if id.IsValid() {
		return id
	}
	return Default()
}
