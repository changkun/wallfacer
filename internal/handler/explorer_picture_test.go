// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/constants"
)

func TestExplorerReadFile_Picture(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newAPI(t, ws)
	read := func(name string, data []byte) *httptest.ResponseRecorder {
		must(t, os.WriteFile(filepath.Join(ws, name), data, 0o600))
		return a.do(http.MethodGet, "/explorer/file?"+url.Values{"path": {filepath.Join(ws, name)}, "workspace": {ws}}.Encode(), "")
	}
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, constants.ExplorerMaxFileSize)...)

	w := read("Shot.PNG", png)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-File-Binary") != "true" {
		t.Errorf("a picture is answered with %d %v", w.Code, w.Header())
	}
	if !bytes.Equal(w.Body.Bytes(), png) {
		t.Errorf("the picture has %d bytes, want %d", w.Body.Len(), len(png))
	}

	wantReply(t, read("huge.png", make([]byte, constants.ExplorerMaxPictureSize+1)), http.StatusRequestEntityTooLarge, `"file_too_large"`)
	// What an SVG says is a text, with the limit of one.
	wantReply(t, read("large.svg", bytes.Repeat([]byte(" "), int(constants.ExplorerMaxFileSize)+1)), http.StatusRequestEntityTooLarge, `"file_too_large"`)
	if w := read("map.svg", []byte("<svg/>")); w.Body.String() != "<svg/>" || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("an SVG is answered with %q %v", w.Body, w.Header())
	}
	// A name does not make a picture of a text, which a browser would refuse to draw.
	if w := read("note.png", []byte("later")); w.Body.String() != "later" || w.Header().Get("X-File-Binary") != "" {
		t.Errorf("a text named as a picture is answered with %q %v", w.Body, w.Header())
	}
}
