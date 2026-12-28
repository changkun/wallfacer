// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/device"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const phoneAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15"

// a phone in the network of a server.
type phone struct {
	sc      *ServerComponents
	host    string // the address that it was given
	cookies []*http.Cookie
}

func (p *phone) ask(t *testing.T, method, target, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	req.RemoteAddr, req.Host = keyGateRemotePeer, p.host
	req.Header.Set("User-Agent", phoneAgent)
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		req.Header.Set("Origin", "http://"+p.host)
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	return serve(p.sc, req)
}

// connect sends the code and keeps the cookie, as a browser does.
func (p *phone) connect(t *testing.T, code string, header ...string) int {
	t.Helper()
	w := p.ask(t, http.MethodPost, "/api/devices/connect", `{"code":"`+code+`"}`, header...)
	if w.Code == http.StatusNoContent {
		p.cookies = w.Result().Cookies()
	}
	return w.Code
}

// atComputer asks as the console on the computer does, and reads the answer into out.
func atComputer(t *testing.T, sc *ServerComponents, key, method, target, body string, out any) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	req.RemoteAddr, req.Host = keyGateLoopbackPeer, "localhost:8080"
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	w := serve(sc, req)
	if out != nil && w.Code < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), out, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, w.Body.String()
}

// TestStart_APhoneGetsInWithACode goes the whole way: a code in the settings, the phone
// that enters it, what it can do then, and its end.
func TestStart_APhoneGetsInWithACode(t *testing.T) {
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "")
	key := ReadServerAPIKey(configDir)
	p := &phone{sc: sc, host: "192.168.1.20:8080"}

	if w := p.ask(t, http.MethodGet, "/api/config", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("before: status %d, want 401", w.Code)
	}
	for _, target := range []string{"/api/devices", "/api/devices/code"} {
		if w := p.ask(t, map[bool]string{true: http.MethodPost, false: http.MethodGet}[strings.HasSuffix(target, "code")], target, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("a stranger at %s: status %d, want 401", target, w.Code)
		}
	}
	if got := p.connect(t, "AAAAAAAA"); got != http.StatusForbidden {
		t.Errorf("without a code: status %d, want 403", got)
	}

	var code device.Code
	if status, body := atComputer(t, sc, key, http.MethodPost, "/api/devices/code", "", &code); status != http.StatusOK {
		t.Fatalf("a code: %d %s", status, body)
	}
	// A page of another server cannot use the browser of the phone for it.
	if got := p.connect(t, code.Code, "Origin", "http://other.example"); got != http.StatusForbidden || len(p.cookies) > 0 {
		t.Errorf("from another page: status %d, want 403", got)
	}
	if got := p.connect(t, code.Code); got != http.StatusNoContent || len(p.cookies) != 1 {
		t.Fatalf("connect: status %d with %d cookies", got, len(p.cookies))
	}
	if c := p.cookies[0]; !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure || c.MaxAge < 86400 {
		t.Errorf("the cookie is %+v, want one that no script and no other page can use, and that stays", c)
	}
	if w := p.ask(t, http.MethodGet, "/api/config", ""); w.Code != http.StatusOK {
		t.Errorf("connected: status %d, want 200", w.Code)
	}
	if w := p.ask(t, http.MethodGet, "/board", ""); strings.Contains(w.Body.String(), key) {
		t.Error("the phone got the key of the server")
	}
	if w := p.ask(t, http.MethodPost, "/api/notices/used", "", "Origin", "http://other.example"); w.Code != http.StatusForbidden {
		t.Errorf("another page with the cookie: status %d, want 403", w.Code)
	}

	var now otherDevices
	if status, body := atComputer(t, sc, key, http.MethodGet, "/api/devices", "", &now); status != http.StatusOK || len(now.Devices) != 1 || now.Devices[0].Name != "iPhone" {
		t.Fatalf("the settings: %d %s", status, body)
	}
	streamed := make(chan int)
	go func() { streamed <- p.ask(t, http.MethodGet, "/api/notices/stream", "").Code }()
	id := now.Devices[0].ID
	if status, body := atComputer(t, sc, key, http.MethodDelete, "/api/devices/"+id, "", nil); status != http.StatusNoContent {
		t.Fatalf("remove: %d %s", status, body)
	}
	testwait.Closed(t, streamed) // it was refused, or ended with the device
	if w := p.ask(t, http.MethodGet, "/api/config", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("removed: status %d, want 401", w.Code)
	}
	if status, _ := atComputer(t, sc, key, http.MethodDelete, "/api/devices/"+id, "", nil); status != http.StatusNotFound {
		t.Errorf("remove it again: status %d, want 404", status)
	}
}

// TestStart_WhatAPhoneReadsEndsWithIt holds that a stream which has begun ends when its
// device is shut out.
func TestStart_WhatAPhoneReadsEndsWithIt(t *testing.T) {
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "")
	key := ReadServerAPIKey(configDir)
	p := &phone{sc: sc, host: "board.example.com"}
	var code device.Code
	atComputer(t, sc, key, http.MethodPost, "/api/devices/code", "", &code)
	if got := p.connect(t, code.Code, "X-Forwarded-Proto", "https", "Origin", "https://board.example.com"); got != http.StatusNoContent || !p.cookies[0].Secure {
		t.Fatalf("connect over HTTPS: status %d, want a cookie for encrypted connections only", got)
	}
	var now otherDevices
	atComputer(t, sc, key, http.MethodGet, "/api/devices", "", &now)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/notices/stream", nil)
	req.RemoteAddr, req.Host = keyGateRemotePeer, p.host
	req.AddCookie(p.cookies[0])
	begun, ended := &begins{ResponseRecorder: httptest.NewRecorder(), at: make(chan struct{})}, make(chan struct{})
	go func() { sc.Srv.Handler.ServeHTTP(begun, req); close(ended) }()
	testwait.Closed(t, begun.at)
	if status, body := atComputer(t, sc, key, http.MethodDelete, "/api/devices/"+now.Devices[0].ID, "", nil); status != http.StatusNoContent {
		t.Fatalf("remove: %d %s", status, body)
	}
	testwait.Closed(t, ended)
}

// begins says when the answer begins.
type begins struct {
	*httptest.ResponseRecorder
	at chan struct{}
}

func (b *begins) Flush() {
	select {
	case <-b.at:
	default:
		close(b.at)
	}
}

func TestDevices_ChooseAnAddress(t *testing.T) {
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "")
	key := ReadServerAPIKey(configDir)
	var now otherDevices
	// The server of a test listens on this computer alone.
	if status, body := atComputer(t, sc, key, http.MethodGet, "/api/devices", "", &now); status != http.StatusOK || len(now.Ways) > 0 || now.Devices == nil || now.Ways == nil {
		t.Fatalf("before: %d %s", status, body)
	}
	if status, body := atComputer(t, sc, key, http.MethodPut, "/api/devices/way", `{"by":"own","address":"board"}`, nil); status != http.StatusBadRequest || !strings.Contains(body, "device_address_wrong") {
		t.Errorf("no address: %d %s", status, body)
	}
	want := device.Way{By: device.ByOwn, Address: "https://board.example.com", Encrypted: true}
	if status, body := atComputer(t, sc, key, http.MethodPut, "/api/devices/way", `{"by":"own","address":"https://board.example.com/"}`, &now); status != http.StatusOK || len(now.Ways) != 1 || now.Ways[0] != want {
		t.Errorf("an address: %d %s", status, body)
	}

	// What cannot be read or saved is said.
	if err := os.RemoveAll(filepath.Join(configDir, "devices.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(configDir, "devices.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if status, body := atComputer(t, sc, key, http.MethodPut, "/api/devices/way", `{"by":"network"}`, nil); status != http.StatusInternalServerError || !strings.Contains(body, "devices_not_saved") {
		t.Errorf("a choice that cannot be kept: %d %s", status, body)
	}
	var code device.Code
	atComputer(t, sc, key, http.MethodPost, "/api/devices/code", "", &code)
	p := &phone{sc: sc, host: "board.example.com"}
	if got := p.connect(t, code.Code); got != http.StatusInternalServerError {
		t.Errorf("a device that cannot be kept: status %d, want 500", got)
	}
}

// TestDevices_LinkLeadsToThePage holds that a message has a link once there is a device
// that can open it.
func TestDevices_LinkLeadsToThePage(t *testing.T) {
	known := device.Open(filepath.Join(t.TempDir(), "devices.json"))
	own, err := device.Own("https://board.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := known.Choose(own); err != nil {
		t.Fatal(err)
	}
	said := func(n notice.Notice) string { return deviceRoutes{known: known}.link(n) }
	about := notice.Notice{Title: "A task waits", Path: "/board?task=t1", Workspace: "w1"}
	if got := said(about); got != "" {
		t.Errorf("without a device the link is %q, want none", got)
	}
	if _, err := known.Connect(known.Offer().Code, "iPhone"); err != nil {
		t.Fatal(err)
	}
	if got, want := said(about), "https://board.example.com/board?task=t1&ws=w1"; got != want {
		t.Errorf("the link is %q, want %q", got, want)
	}
	if got := said(notice.Notice{Title: "The network is back"}); got != "" {
		t.Errorf("without a page the link is %q, want none", got)
	}
}

func TestDeviceName(t *testing.T) {
	for agent, want := range map[string]string{
		phoneAgent: "iPhone",
		"Mozilla/5.0 (Linux; Android 16; Pixel 10) AppleWebKit/537.36": "Android",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)":              "Mac",
		"Mozilla/5.0 (X11; Linux x86_64)":                              "Linux",
		"":                                                             "Device",
	} {
		if got := deviceName(agent); got != want {
			t.Errorf("%q is named %q, want %q", agent, got, want)
		}
	}
}
