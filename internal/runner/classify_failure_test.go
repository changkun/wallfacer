// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// TestClassifyFailure checks that the kind of a failure decides its category,
// also through a wrap, and that words in an error's text decide nothing.
func TestClassifyFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err  error
		want store.FailureCategory
	}{
		{context.DeadlineExceeded, store.FailureCategoryTimeout},
		{&agentError{text: "exit status 1"}, store.FailureCategoryAgentError},
		{&exitError{code: 3}, store.FailureCategoryContainerCrash},
		{errEmptyOutput, store.FailureCategoryContainerCrash},
		{errors.New("exit status 1, empty output, budget exceeded"), store.FailureCategoryUnknown},
		{nil, store.FailureCategoryUnknown},
	} {
		if got := classifyFailure(tc.err); got != tc.want {
			t.Errorf("%v is %q, want %q", tc.err, got, tc.want)
		}
		if tc.err == nil {
			continue
		}
		if got := classifyFailure(fmt.Errorf("a step: %w", tc.err)); got != tc.want {
			t.Errorf("wrapped %v is %q, want %q", tc.err, got, tc.want)
		}
	}
}
