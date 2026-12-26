// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package attachment

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

const svg = "image/svg+xml"

// shown are the types that a browser shows by itself without a program of its own.
// What is in an SVG can run only when it is opened as a page.
var shown = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", svg}

// Shown reports whether a browser can show the file in place of storing it. All
// text is among it, because its type is that of plain text.
func (f File) Shown() bool {
	return strings.HasPrefix(f.Type, "text/plain") || slices.Contains(shown, f.Type)
}

// typeOf says what the content is. The first bytes tell, because a name can say
// anything. HTML and scripts are plain text here, so that no browser runs them.
func typeOf(name string, content io.Reader) (string, error) {
	head := make([]byte, 512) // as much as DetectContentType looks at
	n, err := io.ReadFull(content, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	head = head[:n]
	if n >= 12 && bytes.Equal(head[4:12], []byte("ftypavif")) {
		return "image/avif", nil
	}
	found := http.DetectContentType(head)
	kind, charset, _ := strings.Cut(found, ";")
	switch {
	case !strings.HasPrefix(kind, "text/"):
		return found, nil
	case strings.EqualFold(filepath.Ext(name), ".svg"):
		return svg, nil
	default:
		return "text/plain;" + charset, nil
	}
}
