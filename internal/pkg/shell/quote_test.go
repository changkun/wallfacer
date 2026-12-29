// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shell_test

import (
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// Quoted makes one word of any text, and leaves a plain path as a person writes it.
func TestQuoted(t *testing.T) {
	if runtime.GOOS == "windows" {
		if got := shell.Quoted(`C:\Program Files\w.exe`); got != `"C:\Program Files\w.exe"` || shell.Quoted(`C:\w.exe`) != `C:\w.exe` {
			t.Errorf("got %s", got)
		}
		return
	}
	for _, text := range []string{"", "a b", "it's", `"a"`, "$HOME", "`id`", "~", "a;b", "a\nb", `a\b`, "*", "日本 語", "#a", "!a", "a&b", "(a)"} {
		if out, err := shell.Run(t.Context(), t.TempDir(), "printf %s. "+shell.Quoted(text)); err != nil || out != text+"." {
			t.Errorf("%q comes out as %q, %v", text, out, err)
		}
	}
	for _, text := range []string{"/Volumes/Safe/wallfacer-2026-12-26-090300.zip", "wallfacer", ":8080", "日本語.zip"} {
		if got := shell.Quoted(text); got != text {
			t.Errorf("got %s, want %s as it is", got, text)
		}
	}
}
