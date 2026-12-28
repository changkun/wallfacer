// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package prompts

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// NewDataKey returns a fresh random 16-char hex storage key for a newly
// created workspace. Because it is independent of the folder set, two
// workspaces pointing at the same folders get distinct storage (and distinct
// history), and folders can be added and taken away without moving any.
func NewDataKey() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is unrecoverable for key generation.
		panic(fmt.Sprintf("prompts: generate data key: %v", err))
	}
	return hex.EncodeToString(b[:])
}
