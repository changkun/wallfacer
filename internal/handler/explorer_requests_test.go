// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestExplorerRequest_LargestFile saves the largest text that is allowed, of
// characters that take six bytes each in the request, and refuses one byte more
// because of the file and not because of the request.
func TestExplorerRequest_LargestFile(t *testing.T) {
	t.Parallel()
	const largest = 2 << 20
	ws := t.TempDir()
	a := newAPI(t, ws)
	path := filepath.Join(ws, "large.txt")
	save := func(size int) (code int, answer string) {
		body, err := json.Marshal(map[string]string{
			"workspace": ws, "path": path, "content": strings.Repeat("\x01", size),
		}, jsonopt.Write)
		must(t, err)
		rec := a.do(http.MethodPut, "/api/explorer/file", string(body))
		return rec.Code, rec.Body.String()
	}
	if code, answer := save(largest); code != http.StatusOK {
		t.Fatalf("answer = %d %s, want 200", code, answer)
	}
	if code, answer := save(largest + 1); code != http.StatusRequestEntityTooLarge || !strings.Contains(answer, `"file_too_large"`) {
		t.Errorf("answer = %d %s, want 413 with file_too_large", code, answer)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != largest {
		t.Errorf("file = %v (%v), want the first save", info, err)
	}
}
