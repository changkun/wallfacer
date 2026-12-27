// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package wholefile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Windows does not replace a file that is open. Everywhere else this passes by itself.
func TestWrite_WhileSomebodyReads(t *testing.T) {
	for name, write := range map[string]func(string) error{
		"Write":     func(file string) error { return Write(file, []byte(`"new"`), 0o600) },
		"WriteJSON": func(file string) error { return WriteJSON(file, "new", 0o600) },
		"WriteSync": func(file string) error { return WriteSync(file, []byte(`"new"`), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "kept.json")
			if err := os.WriteFile(file, []byte(`"old"`), 0o600); err != nil {
				t.Fatal(err)
			}
			reading, err := os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			read := time.AfterFunc(50*time.Millisecond, func() { _ = reading.Close() })
			t.Cleanup(func() {
				if read.Stop() {
					_ = reading.Close()
				}
			})
			if err := write(file); err != nil {
				t.Fatal(err)
			}
			if text, err := os.ReadFile(file); err != nil || string(text) != `"new"` {
				t.Errorf("the file has %q, %v", text, err)
			}
		})
	}
}

func TestWrite_WhereNoFileCanBe(t *testing.T) {
	if err := Write(filepath.Join(t.TempDir(), "none", "kept.json"), nil, 0o600); err == nil {
		t.Error("a file was written into a folder that is not there")
	}
}
