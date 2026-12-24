// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt/jsontest"
)

// TestJSONTypesReadAndWriteWhatEncodingJSONWrote holds every type of this
// package that carries a json tag to testdata/wire_v1.txt, the record of what
// encoding/json wrote for it before the tree moved to encoding/json/v2.
func TestJSONTypesReadAndWriteWhatEncodingJSONWrote(t *testing.T) {
	jsontest.RoundTrip(t, "testdata/wire_v1.txt",
		new(ExecutionEnvironment),
		new(OversightPhase),
		new(PayloadLimits),
		new(PromptRoundData),
		new(PromptRoundRevertData),
		new(RefinementJob),
		new(RefinementMessage),
		new(RefinementSession),
		new(RetryRecord),
		new(SpanData),
		new(SpanResult),
		new(Task),
		new(TaskCommit),
		new(TaskEvent),
		new(TaskOversight),
		new(TaskSearchResult),
		new(TaskSummary),
		new(TaskUsage),
		new(Tombstone),
		new(TurnUsageRecord),
	)
}
