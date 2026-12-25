// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oauth_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/oauth"
)

// Every page that is open in the browser can lead it here with words of its own.
func TestCallbackServer_ThePageShowsWhatItWasGivenAsText(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"error", "error_description"} {
		srv, err := oauth.NewCallbackServer(t.Context(), 0, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		q := url.Values{"error": {"access_denied"}}
		q.Set(field, `<script>alert("x")</script>`)
		page, err := open(t, srv, q.Encode())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(page, "<script>") || !strings.Contains(page, "&lt;script&gt;") {
			t.Errorf("%s is part of the page: %s", field, page)
		}
	}
}

// Whoever waits for the browser goes on and closes the server as soon as it was there.
// Many do so at once here, as a server that closes too early is only sometimes too early.
func TestCallbackServer_ThePageArrivesBeforeTheServerCloses(t *testing.T) {
	t.Parallel()
	var browsers sync.WaitGroup
	for range 20 {
		browsers.Go(func() {
			for range 20 {
				srv, err := oauth.NewCallbackServer(t.Context(), 0, "")
				if err != nil {
					t.Error(err)
					return
				}
				closed := make(chan struct{})
				go func() {
					defer close(closed)
					defer srv.Close()
					if _, err := srv.Wait(); err != nil {
						t.Error(err)
					}
				}()
				page, err := open(t, srv, "code=1")
				<-closed
				if err != nil || !strings.HasSuffix(page, "</html>") {
					t.Errorf("the browser got %q, %v", page, err)
					return
				}
			}
		})
	}
	browsers.Wait()
}

// open does what a browser does that is sent back with a query.
func open(t *testing.T, srv *oauth.CallbackServer, query string) (page string, err error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/?%s", srv.Port(), query), nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // the page was read
	raw, err := io.ReadAll(resp.Body)
	return string(raw), err
}
