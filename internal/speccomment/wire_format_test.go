// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speccomment

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt/jsontest"
)

// TestJSONTypesReadAndWriteWhatEncodingJSONWrote holds the stored and relayed spec comments
// to the bytes encoding/json produced for them; see jsontest.RoundTrip.
func TestJSONTypesReadAndWriteWhatEncodingJSONWrote(t *testing.T) {
	jsontest.RoundTrip(t, "testdata/wire_v1.txt",
		new(Anchor),
		new(Comment),
		new(Thread),
		new(Event),
	)
}
