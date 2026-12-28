// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFolderPickerArgs(t *testing.T) {
	t.Parallel()
	t.Run("darwin uses osascript choose folder", func(t *testing.T) {
		name, args, ok := folderPickerArgs("darwin", "Pick one")
		if !ok || name != "osascript" {
			t.Fatalf("darwin: name=%q ok=%v", name, ok)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "choose folder") || !strings.Contains(joined, "POSIX path") {
			t.Errorf("darwin args missing the choose-folder script: %q", joined)
		}
	})
	t.Run("linux uses zenity directory selection", func(t *testing.T) {
		name, args, ok := folderPickerArgs("linux", "Pick one")
		if !ok || name != "zenity" {
			t.Fatalf("linux: name=%q ok=%v", name, ok)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--directory") || !strings.Contains(joined, "--file-selection") {
			t.Errorf("linux args missing directory flags: %q", joined)
		}
	})
	t.Run("unsupported platforms report no picker", func(t *testing.T) {
		for _, goos := range []string{"windows", "plan9", ""} {
			if _, _, ok := folderPickerArgs(goos, "x"); ok {
				t.Errorf("%q should report no native picker", goos)
			}
		}
	})
}

// TestHostRoute_PickFolder runs a stand-in for the platform's folder dialog. A
// chosen folder is returned, and a dialog closed without a choice is reported
// as cancelled. Without a dialog program, for a browser on another machine, and
// when the dialog cannot be opened, the request is not supported.
func TestHostRoute_PickFolder(t *testing.T) {
	program, ok := map[string]string{"darwin": "osascript", "linux": "zenity"}[runtime.GOOS]
	e := edgeOver(t, t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin) // only the stand-in can be found
	t.Setenv("DISPLAY", ":0")
	from := "127.0.0.1:5000"
	call := func(fn http.HandlerFunc) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.RemoteAddr = from
		req.Host = "localhost:8080"
		rec := httptest.NewRecorder()
		fn(rec, req)
		return rec
	}
	pick := func() *httptest.ResponseRecorder { return call(PickFolder) }
	// The list says beforehand whether there is a window.
	announced := func(want bool) {
		t.Helper()
		wantResponse(t, call(e.core.ListWorkspaces), http.StatusOK, fmt.Sprintf(`"folder_window":%t`, want))
	}
	announced(false)
	wantResponse(t, pick(), http.StatusNotImplemented, "folder_picker_unavailable")
	if !ok {
		t.Skip("no folder dialog on this platform")
	}
	for _, tc := range []struct{ name, script, want string }{
		{"a folder is chosen", "echo '/work/my repo'", `"path":"/work/my repo"`},
		{"the dialog is closed", "echo 'execution error: User canceled. (-128)' >&2; exit 1", `"cancelled":true`},
		{"nothing is chosen", "echo", `"cancelled":true`},
	} {
		if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Run(tc.name, func(t *testing.T) { wantResponse(t, pick(), http.StatusOK, tc.want) })
	}
	announced(true)
	from = "192.0.2.7:5000" // a browser on another machine would not see the window
	announced(false)
	wantResponse(t, pick(), http.StatusNotImplemented, "folder_picker_unavailable")
	from = "127.0.0.1:5000"
	if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, pick(), http.StatusNotImplemented, "folder_picker_unavailable")
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		announced(false)
	}
}
