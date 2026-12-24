// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt/jsontest"
)

// TestJSONTypesReadAndWriteWhatEncodingJSONWrote holds the frames of the coordination connection
// to the bytes encoding/json produced for them; see jsontest.RoundTrip.
func TestJSONTypesReadAndWriteWhatEncodingJSONWrote(t *testing.T) {
	jsontest.RoundTrip(t, "testdata/wire_v1.txt",
		new(Envelope),
		new(Manifest),
		new(WorkspaceRef),
	)
}
