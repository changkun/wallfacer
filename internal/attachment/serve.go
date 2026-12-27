// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package attachment

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
)

// TooLarge answers a request to keep a file with more than [MostBytes].
var TooLarge = failure.New(http.StatusRequestEntityTooLarge, "attached_file_too_large",
	fmt.Sprintf("A file can have %d MB at most.", MostBytes>>20))

// policy keeps what is in a file from running and from asking anybody for anything, also
// when it is opened as a page of its own.
const policy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// Serve answers a browser with the file. It comes from the same place as the pages of
// Wallfacer do, and it must not be able to do what they can.
func (f File) Serve(w http.ResponseWriter, r *http.Request, changed time.Time, content io.ReadSeeker) {
	how := "attachment"
	if f.Shown() {
		how = "inline"
	}
	w.Header().Set("Content-Type", f.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": f.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("Cache-Control", "private, no-cache") // another file can get the name of one that was removed
	http.ServeContent(w, r, "", changed, content)
}
