// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt/jsontest"
)

// TestJSONTypesReadAndWriteWhatEncodingJSONWrote holds the stored token and the GitHub payloads
// to the bytes encoding/json produced for them; see jsontest.RoundTrip.
func TestJSONTypesReadAndWriteWhatEncodingJSONWrote(t *testing.T) {
	jsontest.RoundTrip(t, "testdata/wire_v1.txt",
		new(PullRequest),
		new(Comment),
		new(prPayload),
		new(commentPayload),
		new(Token),
		new(CreatePullParams),
	)
}
