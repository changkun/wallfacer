// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package awake

import (
	"runtime"
	"testing"
)

func TestSystem(t *testing.T) {
	t.Parallel()
	held, err := System()
	if err != nil {
		if runtime.GOOS == "linux" {
			t.Skipf("whether there is something to ask depends on the desktop: %v", err)
		}
		t.Fatal(err)
	}
	held.Release()
	<-held.Ended()
}
