// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/running"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// liveServer is a server command running in this process.
type liveServer struct {
	URL string
	key string // sent as the bearer token when set
}

// startCommand runs a server command on a free port of this machine, waits
// until it answers and returns its address. The command is stopped the way an
// operator stops it, with SIGTERM, and must return before the test ends.
func startCommand(t *testing.T, run func(addr string)) *liveServer {
	t.Helper()
	addr := freeAddress(t)
	return startCommandAt(t, addr, func() { run(addr) })
}

// freeAddress returns an address of this machine that nobody listens on.
//
// The command that gets it listens a moment later and ends the process when
// somebody was faster. So the port lies below those that a system hands out by
// itself, to every other listener and connection on the machine.
func freeAddress(t *testing.T) string {
	t.Helper()
	var err error
	for range 100 {
		var ln net.Listener
		if ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(20000+rand.IntN(12000)))); err != nil {
			continue
		}
		addr := ln.Addr().String()
		if err := ln.Close(); err != nil {
			t.Fatal(err)
		}
		return addr
	}
	t.Fatalf("no free port: %v", err)
	return ""
}

// startCommandAt is startCommand for one that has to know its address before it
// starts.
func startCommandAt(t *testing.T, addr string, run func()) *liveServer {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot send itself the signal that stops the server")
	}
	// While this channel is registered, a SIGTERM the command does not catch
	// does not end the test process.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGTERM)
	done := make(chan struct{})
	go func() { defer close(done); run() }()
	t.Cleanup(func() {
		defer signal.Stop(caught)
		// A signal reaches every server in the process, so another one's may
		// have stopped this one already and lie in the channel.
		select {
		case <-caught:
		default:
		}
		self, err := os.FindProcess(os.Getpid())
		if err == nil {
			err = self.Signal(syscall.SIGTERM)
		}
		if err != nil {
			t.Errorf("stop the server: %v", err)
			return
		}
		// The signal may arrive on another thread, later than Signal returns.
		// Once nobody listens for it, it would end the test process.
		<-caught
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("the server still runs 20 s after SIGTERM")
		}
	})
	s := &liveServer{URL: "http://" + addr}
	waittest.For(t, 20*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
	return s
}

// startRun starts `wallfacer run` with the config directory dir. lines are
// added to its env file. Nothing it does reaches past this machine: the agent
// CLI is a file that is never run, the sign-in service is a closed port unless
// lines name another, and there is no coordinator unless they name one.
func startRun(t *testing.T, dir string, docs fs.FS, lines ...string) *liveServer {
	t.Helper()
	for _, k := range []string{
		"AUTH_URL", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_AUDIENCE", "AUTH_ISSUER", "AUTH_JWKS_URL", "AUTH_REDIRECT_URL", "AUTH_COOKIE_KEY",
		"WALLFACER_SERVER_API_KEY", "WALLFACER_COORDINATION", "WALLFACER_COORDINATION_URL", "ADDR", "DATA_DIR", "ENV_FILE", "LOG_FORMAT",
	} {
		t.Setenv(k, "")
	}
	env := filepath.Join(dir, ".env")
	lines = append([]string{"WALLFACER_HOST_CLAUDE_BINARY=" + env, "AUTH_URL=http://127.0.0.1:1", "WALLFACER_SERVER_API_KEY=key-1"}, lines...)
	if err := os.WriteFile(env, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startCommand(t, func(addr string) {
		RunServer(dir, []string{"-no-browser", "-addr", addr}, edgetest.Console(), docs)
	})
	s.key = "key-1"
	return s
}

// do sends a request and returns the response with its body read.
func (s *liveServer) do(t *testing.T, method, path, body string) (*http.Response, string) {
	t.Helper()
	return s.doWith(t, method, path, body, http.Header{})
}

// doWith is do with header added to the request.
func (s *liveServer) doWith(t *testing.T, method, path, body string, header http.Header) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	if s.key != "" {
		req.Header.Set("Authorization", "Bearer "+s.key)
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: read: %v", method, path, err)
	}
	return resp, string(b)
}

// getJSON reads a 200 answer into v.
func (s *liveServer) getJSON(t *testing.T, path string, v any) {
	t.Helper()
	resp, body := s.do(t, http.MethodGet, path, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", path, resp.StatusCode, body)
	}
	if err := json.Unmarshal([]byte(body), v, jsonopt.Read); err != nil {
		t.Fatalf("GET %s: %v: %s", path, err, body)
	}
}

// fakeBrowser takes the place of what opens a browser, and returns the file into which it
// writes the address that it got last.
func fakeBrowser(t *testing.T) (opened string) {
	t.Helper()
	bin := t.TempDir()
	opened = filepath.Join(bin, "opened")
	launcher := filepath.Join(bin, browserLauncher(t))
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\necho \"$1\" > '"+opened+".tmp' && mv '"+opened+".tmp' '"+opened+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return opened
}

// TestCommand_RunTwice holds that a second `wallfacer run` with the same folder starts no
// server. It opens the one that runs, unless no browser is wanted, and ends.
func TestCommand_RunTwice(t *testing.T) {
	ownSignIn(t)
	dir, opened := t.TempDir(), fakeBrowser(t)
	first, err := running.Take(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	console := httptest.NewServer(http.NotFoundHandler())
	defer console.Close()
	first.AnswersAt(console.URL)

	again := func(flags ...string) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			RunServer(dir, append(flags, "-addr", freeAddress(t)), edgetest.Console(), edgetest.Docs())
		}()
		testwait.Closed(t, done)
	}
	again("-no-browser")
	if _, err := os.Stat(opened); !os.IsNotExist(err) {
		t.Errorf("a browser was opened with -no-browser: %v", err)
	}
	again()
	if got, err := os.ReadFile(opened); err != nil || string(got) != console.URL+"\n" {
		t.Errorf("the browser got %q (%v), want the server that runs", got, err)
	}
}

// TestCommand_RunOpensTheBoard holds that `wallfacer run` hands the browser
// the address the board answers on, and that the page carries the server key.
func TestCommand_RunOpensTheBoard(t *testing.T) {
	dir, opened := t.TempDir(), fakeBrowser(t)
	ownSignIn(t)
	env := filepath.Join(dir, "my.env")
	if err := os.WriteFile(env, []byte("WALLFACER_HOST_CLAUDE_BINARY="+env+"\nWALLFACER_SERVER_API_KEY=key-1\nAUTH_URL=http://127.0.0.1:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startCommand(t, func(addr string) {
		RunServer(dir, []string{"-addr", addr, "-env-file", env, "-data", filepath.Join(dir, "tasks")}, edgetest.Console(), edgetest.Docs())
	})

	var got []byte
	waittest.For(t, 20*time.Second, func() bool {
		var err error
		got, err = os.ReadFile(opened)
		return err == nil
	})
	if string(got) != s.URL+"\n" {
		t.Errorf("the browser got %q, want %s", got, s.URL)
	}
	if resp, body := s.do(t, http.MethodGet, "/", ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"serverApiKey":"key-1"`) {
		t.Errorf("page = %d %s, want the page with the key", resp.StatusCode, body)
	}
	if resp, body := s.doWith(t, http.MethodGet, "/api/config", "", http.Header{"Authorization": {"Bearer key-1"}}); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"version":"dev"`) {
		t.Errorf("configuration = %d %s, want it to name the version", resp.StatusCode, body)
	}
	if resp, _ := s.do(t, http.MethodGet, "/api/config", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("API without the key: status %d, want 401", resp.StatusCode)
	}
}

// TestCommand_RunKeepsEarlierState starts on a config directory of an earlier
// version. The workspace opens with its tasks, which the metrics count, and
// the agent sessions move to their present place.
func TestCommand_RunKeepsEarlierState(t *testing.T) {
	ownSignIn(t)
	dir, folder := t.TempDir(), t.TempDir()
	groups, err := json.Marshal([]map[string]any{{"workspaces": []string{folder}}}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	writeSpecFile(t, filepath.Join(dir, "workspace-groups.json"), string(groups))
	writeSpecFile(t, filepath.Join(dir, "planning", "group", "usage.jsonl"), "{}\n")

	sum := sha256.Sum256([]byte(folder)) // the tasks were under the paths of the folders
	tasks, err := storetest.NewFileStore(t, filepath.Join(dir, "data", hex.EncodeToString(sum[:8])))
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range []store.FailureCategory{store.FailureCategoryTimeout, store.FailureCategoryTimeout, "", "archived"} {
		task, err := tasks.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
		if err != nil {
			t.Fatal(err)
		}
		if err := tasks.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusFailed); err != nil {
			t.Fatal(err)
		}
		if category == "archived" {
			err = tasks.SetTaskArchived(t.Context(), task.ID, true)
		} else if category != "" {
			err = tasks.SetTaskFailureCategory(t.Context(), task.ID, category)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	tasks.Close()

	s := startRun(t, dir, edgetest.Docs())
	var metrics string
	waittest.For(t, 20*time.Second, func() bool { // the server answers while it still opens its workspaces
		_, metrics = s.do(t, http.MethodGet, "/metrics", "")
		return strings.Contains(metrics, "wallfacer_tasks_total{")
	})
	for _, want := range []string{
		`wallfacer_tasks_total{archived="false",status="failed"} 3`,
		`wallfacer_tasks_total{archived="true",status="failed"} 1`,
		`wallfacer_failed_tasks_by_category{category="timeout"} 2`,
		`wallfacer_failed_tasks_by_category{category="unknown"} 1`,
		`wallfacer_circuit_breaker_open 0`,
		`wallfacer_running_containers 0`,
	} {
		if !strings.Contains(metrics, want+"\n") {
			t.Errorf("metrics lack %q:\n%s", want, metrics)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "agent-sessions", "group", "usage.jsonl")); err != nil {
		t.Errorf("the earlier agent session did not move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "planning")); !os.IsNotExist(err) {
		t.Errorf("the former directory is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "workspaces.json")); err != nil {
		t.Errorf("the workspace was not recorded anew: %v", err)
	}
}

// TestCommand_RunDocs holds the documentation the board serves: which pages
// are listed in which order, their text, their pictures and the search.
func TestCommand_RunDocs(t *testing.T) {
	ownSignIn(t)
	long := strings.Repeat("word ", 40)
	docs := fstest.MapFS{
		"docs/guide/usage.md": {Data: []byte("# Manual\n\n[Skipped](zebra.md)\n\n## Reading Order\n\n### 1. First steps\n\n- [Two](two.md)\n- [Gone](gone.md)\n- [Elsewhere](../internals/one.md)\n\n### 2. More\n\n[One](one.md)\n\n## After\n\n[Zebra](zebra.md)\n")},
		"docs/guide/one.md":   {Data: []byte("# One\n\n" + long + "the needle\n here " + long)},
		"docs/guide/two.md":   {Data: []byte("# Two needles\n\n## Part\n\n  First paragraph.  \nSecond.\n")},
		"docs/guide/zebra.md": {Data: []byte("No heading here.\n")},
		"docs/guide/pic.png":  {Data: []byte("png bytes")},

		"docs/internals/internals.md": {Data: []byte("## Reading Order\n\n### 1. First\n\n[Deep](deep.md)\n[Gone](gone.md)\n")},
		"docs/internals/deep.md":      {Data: []byte("# Deep\n")},
		"docs/internals/other.md":     {Data: []byte("# Other\n")},
	}
	for name := range map[string]string{"a.jpg": "", "a.jpeg": "", "a.svg": "", "a.webp": "", "a.gif": ""} {
		docs["docs/guide/"+name] = &fstest.MapFile{Data: []byte("picture")}
	}
	s := startRun(t, t.TempDir(), docs)

	type page struct {
		Slug     string `json:"slug"`
		Title    string `json:"title"`
		Category string `json:"category"`
		Section  string `json:"section"`
		Order    int    `json:"order"`
	}
	var pages []page
	s.getJSON(t, "/api/docs", &pages)
	want := []page{
		{"guide/usage", "Manual", "guide", "1. First steps", 0},
		{"guide/two", "Two needles", "guide", "1. First steps", 1},
		{"guide/one", "One", "guide", "2. More", 2},
		{"guide/zebra", "zebra", "guide", "", 0},
		{"internals/internals", "Technical Internals", "internals", "", 0},
		{"internals/deep", "Deep", "internals", "", 1},
		{"internals/other", "Other", "internals", "", 0},
	}
	if !slices.Equal(pages, want) {
		t.Errorf("pages = %+v\nwant    %+v", pages, want)
	}

	for _, tt := range []struct {
		path, contentType, body string
		status                  int
	}{
		{"/api/docs/guide/zebra", "text/markdown; charset=utf-8", "No heading here.\n", 200},
		{"/api/docs/guide/gone", "", "", 404},
		{"/api/docs-asset/guide/pic.png", "image/png", "png bytes", 200},
		{"/api/docs-asset/guide/a.jpg", "image/jpeg", "picture", 200},
		{"/api/docs-asset/guide/a.jpeg", "image/jpeg", "picture", 200},
		{"/api/docs-asset/guide/a.svg", "image/svg+xml", "picture", 200},
		{"/api/docs-asset/guide/a.webp", "image/webp", "picture", 200},
		{"/api/docs-asset/guide/a.gif", "image/gif", "picture", 200},
		{"/api/docs-asset/guide/one.md", "", "", 404},
		{"/api/docs-asset/guide/gone.png", "", "", 404},
	} {
		resp, body := s.do(t, http.MethodGet, tt.path, "")
		if resp.StatusCode != tt.status {
			t.Errorf("GET %s: status %d, want %d", tt.path, resp.StatusCode, tt.status)
		} else if tt.status == 200 && (body != tt.body || resp.Header.Get("Content-Type") != tt.contentType) {
			t.Errorf("GET %s = %s %q, want %s %q", tt.path, resp.Header.Get("Content-Type"), body, tt.contentType, tt.body)
		}
	}

	type hit struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Snippet string `json:"snippet"`
	}
	for query, want := range map[string][]hit{
		"NEEDLE": {
			{"guide/two", "Two needles", "First paragraph."},
			{"guide/one", "One", "… " + strings.Repeat("word ", 13) + "the needle here " + strings.Repeat("word ", 12) + "…"},
		},
		"no heading": {{"guide/zebra", "zebra", "No heading here."}},
		"n":          {},
		"nowhere":    {},
	} {
		var got []hit
		s.getJSON(t, "/api/docs-search?q="+url.QueryEscape(query), &got)
		if got == nil || !slices.Equal(got, want) {
			t.Errorf("search %q = %+v\nwant %+v", query, got, want)
		}
	}
}

// TestCommand_RunDocsSearchInAnyText holds that the excerpt shows the match
// when letters before it change length in lowercase: Ⱥ grows and İ shrinks.
func TestCommand_RunDocsSearchInAnyText(t *testing.T) {
	ownSignIn(t)
	s := startRun(t, t.TempDir(), fstest.MapFS{
		"docs/guide/grow.md":   {Data: []byte("# Grow\n" + strings.Repeat("Ⱥ", 300) + " first Needle")},
		"docs/guide/shrink.md": {Data: []byte("# Shrink\n" + strings.Repeat("İ", 300) + " second Needle and after")},
		"docs/guide/upper.md":  {Data: []byte("# Upper\nÄPFEL and more")},
	})
	for query, want := range map[string][]string{
		"needle": {"first Needle", "second Needle and after"},
		"äpfel":  {"Upper ÄPFEL and more"},
	} {
		var hits []struct {
			Snippet string `json:"snippet"`
		}
		s.getJSON(t, "/api/docs-search?q="+url.QueryEscape(query), &hits)
		if len(hits) != len(want) {
			t.Fatalf("search %q: %d hits, want %d", query, len(hits), len(want))
		}
		for i, hit := range hits {
			if !strings.HasSuffix(hit.Snippet, want[i]) {
				t.Errorf("search %q: excerpt %q, want it to end in %q", query, hit.Snippet, want[i])
			}
		}
	}
}

// TestCommand_RunUnknownPage holds that a browser without the key gets the
// console for an address nobody knows, so the console can say so itself.
func TestCommand_RunUnknownPage(t *testing.T) {
	ownSignIn(t)
	browser := &liveServer{URL: startRun(t, t.TempDir(), edgetest.Docs()).URL}
	if resp, body := browser.do(t, http.MethodGet, "/nope", ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, `id="app"`) {
		t.Errorf("GET /nope = %d %q, want the console", resp.StatusCode, body)
	}
	if resp, body := browser.do(t, http.MethodGet, "/api/nope", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /api/nope without the key = %d %q, want 401", resp.StatusCode, body)
	}
}

// TestCommand_RunFeedbackWithoutAccount holds that a signed-out user of a local
// run can answer a task.
func TestCommand_RunFeedbackWithoutAccount(t *testing.T) {
	ownSignIn(t)
	s := startRun(t, t.TempDir(), edgetest.Docs())
	in := s.createWorkspace(t, t.TempDir())
	id := s.createTask(t, in)
	// The task is in the backlog, so the message waits for its first turn.
	if resp, body := s.do(t, http.MethodPost, in+"/tasks/"+id+"/feedback", `{"message":"go on"}`); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"waits"`) {
		t.Errorf("feedback without an account = %d %q, want it to be accepted", resp.StatusCode, body)
	}
}

// TestCommand_RunWithoutFolder asks for everything that makes work run in a
// folder, and for the board, in a workspace of which only the history is left.
func TestCommand_RunWithoutFolder(t *testing.T) {
	ownSignIn(t)
	dir := t.TempDir()
	if err := workspace.SaveGroups(dir, []workspace.Workspace{{ID: workspacetest.ID, DataKey: "history", Dormant: true}}); err != nil {
		t.Fatal(err)
	}
	s := startRun(t, dir, edgetest.Docs())
	const id = "8d2b6f0e-6c0f-4a51-9d0a-3f2f7f0f7f01"
	for _, target := range []string{
		"/tasks", "/tasks/batch",
		"/tasks/" + id + "/feedback", "/tasks/" + id + "/resume", "/tasks/" + id + "/sync",
		"/tasks/" + id + "/test", "/tasks/" + id + "/review",
		"/routines", "/routines/" + id + "/trigger",
	} {
		s.fails(t, http.MethodPost, workspacetest.Address+target, http.StatusServiceUnavailable, "no_workspace")
	}
	if resp, body := s.do(t, http.MethodGet, workspacetest.Address+"/tasks", ""); resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Errorf("GET /tasks = %d %q, want an empty board", resp.StatusCode, body)
	}
}

// TestCommand_RunRefusesLargeRequests sends each kind of request that carries
// JSON more than the board takes, and a file of an ordinary size.
func TestCommand_RunRefusesLargeRequests(t *testing.T) {
	ownSignIn(t)
	folder := t.TempDir()
	s := startRun(t, t.TempDir(), edgetest.Docs())
	in := s.createWorkspace(t, folder)
	tooLarge := `{"x":"` + strings.Repeat("a", 1<<20) + `"}`
	for _, target := range []string{
		"POST " + in + "/tasks", "PUT " + in + "/automation", "PUT /api/env",
		"POST /api/workspaces", "PUT /api/workspaces/" + path.Base(in),
		"POST /api/agents", "POST /api/flows", "POST /api/me/switch-org", "POST /api/auth/device/start",
		"POST /api/github/pulls", "POST /api/github/comments",
	} {
		method, path, _ := strings.Cut(target, " ")
		if resp, body := s.do(t, method, path, tooLarge); resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("%s with over a mebibyte = %d %q, want 413", target, resp.StatusCode, body)
		}
	}

	name, content := filepath.Join(folder, "notes.txt"), strings.Repeat("a\n", 1<<20-1)
	request, err := json.Marshal(map[string]string{"path": name, "workspace": folder, "content": content}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	if resp, body := s.do(t, http.MethodPut, in+"/explorer/file", string(request)); resp.StatusCode != http.StatusOK {
		t.Errorf("save a file of two mebibytes = %d %q", resp.StatusCode, body)
	}
	if saved, err := os.ReadFile(name); err != nil || string(saved) != content {
		t.Errorf("the saved file holds %d bytes (%v), want %d", len(saved), err, len(content))
	}
}

// createTask creates a task in the workspace with this address and returns its id.
func (s *liveServer) createTask(t *testing.T, in string) string {
	t.Helper()
	resp, body := s.do(t, http.MethodPost, in+"/tasks", `{"prompt":"p"}`)
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &task, jsonopt.Read); err != nil || task.ID == "" {
		t.Fatalf("create a task: %d %s", resp.StatusCode, body)
	}
	return task.ID
}

// TestCommand_RunOpensFilesInTheBrowser opens what the console shows in an
// image or a download, which carry the key in the address; an artifact, whose
// address carries a ticket; and the transcript of a task, which the console
// reads with the key in a header.
func TestCommand_RunOpensFilesInTheBrowser(t *testing.T) {
	ownSignIn(t)
	dir, folder := t.TempDir(), t.TempDir()
	writeSpecFile(t, filepath.Join(folder, "artifacts", "deck.html"), "<h1>Deck</h1>")
	s := startRun(t, dir, fstest.MapFS{"docs/guide/images/board.png": {Data: []byte("a picture")}})
	in := s.createWorkspace(t, folder)
	logs := in + "/tasks/" + s.createTask(t, in) + "/logs"
	if resp, body := s.do(t, http.MethodGet, logs, ""); resp.StatusCode/100 != 2 {
		t.Errorf("transcript with the key in the header: %d %s", resp.StatusCode, body)
	}

	key, browser := url.QueryEscape(s.key), &liveServer{URL: s.URL}
	for path, want := range map[string]string{
		"/api/docs-asset/guide/images/board.png": "a picture",
		logs:                                     "",
	} {
		if resp, _ := browser.do(t, http.MethodGet, path, ""); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without the key: %d, want 401", path, resp.StatusCode)
		}
		if resp, body := browser.do(t, http.MethodGet, path+"?token="+key, ""); resp.StatusCode/100 != 2 || !strings.Contains(body, want) {
			t.Errorf("GET %s with the key in the address: %d %q, want %q", path, resp.StatusCode, body, want)
		}
	}

	var list struct {
		Artifacts []handler.ArtifactInfo `json:"artifacts"`
	}
	s.getJSON(t, in+"/artifacts", &list)
	if len(list.Artifacts) != 1 || strings.Contains(list.Artifacts[0].URL, s.key) {
		t.Fatalf("artifacts = %+v, want the deck at an address without the key", list.Artifacts)
	}
	if resp, body := browser.do(t, http.MethodGet, list.Artifacts[0].URL, ""); resp.StatusCode != http.StatusOK || body != "<h1>Deck</h1>" {
		t.Errorf("GET %s = %d %q, want the deck", list.Artifacts[0].URL, resp.StatusCode, body)
	}
}

// TestCommand_RunGitHubConnection holds that the connection goes through the app
// of the settings, that nobody has to be signed in for it, and that it is there
// after a restart. The tokens of the connection that was borrowed before are
// deleted.
func TestCommand_RunGitHubConnection(t *testing.T) {
	gh, dir := githubtest.New(t), t.TempDir()
	start := func(t *testing.T) *liveServer {
		return startRun(t, dir, edgetest.Docs(), "WALLFACER_COORDINATION=0", "WALLFACER_GITHUB_URL="+gh.App.URL, "WALLFACER_GITHUB_CLIENT_ID="+gh.App.ClientID, "WALLFACER_GITHUB_APP="+gh.App.Name)
	}
	borrowed := filepath.Join(dir, "github", "1f3a.json")
	if err := os.MkdirAll(filepath.Dir(borrowed), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(borrowed, []byte(`{"access_token":"ghu_old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var status github.Status
	t.Run("connect", func(t *testing.T) {
		s := start(t)
		if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
			t.Errorf("the borrowed token is still there (%v)", err)
		}
		if resp, body := s.do(t, http.MethodPost, "/api/github/connect", ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("connect: %d %s", resp.StatusCode, body)
		}
		gh.Allow("octo")
		waittest.For(t, 20*time.Second, func() bool {
			s.getJSON(t, "/api/github", &status)
			return status.Login == "octo"
		})
	})
	t.Run("after a restart", func(t *testing.T) {
		start(t).getJSON(t, "/api/github", &status)
		if status.Login != "octo" || status.App != gh.App {
			t.Errorf("status = %+v, want the account and the app from before", status)
		}
	})
}

// A hook or an alias of git that starts the server names its own repository to all that runs in
// it.
func TestCommand_RunFromAHookOfGit(t *testing.T) {
	hook, folder := testrepo.New(t, "a.txt", "a"), testrepo.New(t, "a.txt", "a")
	if err := cmdexec.Git(folder, "switch", "-q", "-c", "theirs").Run(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", filepath.Join(hook, ".git"))
	s := startRun(t, t.TempDir(), nil)
	at := s.createWorkspace(t, folder)
	if _, status := s.do(t, http.MethodGet, at+"/git/status", ""); !strings.Contains(status, `"theirs"`) {
		t.Errorf("the state of the folder is %s", status)
	}
}

// createWorkspace creates a workspace of one folder and returns its address.
func (s *liveServer) createWorkspace(t *testing.T, folder string) string {
	t.Helper()
	body := fmt.Sprintf(`{"name":"w","folders":[%q]}`, folder)
	resp, got := s.do(t, http.MethodPost, "/api/workspaces", body)
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(got), &made, jsonopt.Read); err != nil || made.ID == "" || resp.StatusCode/100 != 2 {
		t.Fatalf("create a workspace: %d %s", resp.StatusCode, got)
	}
	return "/api/o/local/w/" + made.ID
}
