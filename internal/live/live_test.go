// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/sse"
)

// livePage is the page at the other end of a live connection.
type livePage struct {
	t    *testing.T
	conn *websocket.Conn
	// What has come for each stream.
	status map[uint32]int
	text   map[uint32]string
	ended  map[uint32]bool
	beats  int
}

// anybody takes every page for one of this server.
func anybody(*http.Request) bool { return true }

// serveLive serves live and returns its address. The test ends when every
// connection has, which closing the server does not wait for.
func serveLive(t *testing.T, live http.HandlerFunc) string {
	t.Helper()
	var connections sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connections.Add(1)
		defer connections.Done()
		live(w, r)
	}))
	t.Cleanup(func() {
		srv.Close()
		connections.Wait()
	})
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func openLivePage(t *testing.T, routes http.Handler) *livePage {
	t.Helper()
	conn, _, err := websocket.Dial(t.Context(), serveLive(t, Over(routes, anybody)), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &livePage{t: t, conn: conn, status: map[uint32]int{}, text: map[uint32]string{}, ended: map[uint32]bool{}}
}

func (p *livePage) say(message string) {
	p.t.Helper()
	if err := p.conn.Write(p.t.Context(), websocket.MessageText, []byte(message)); err != nil {
		p.t.Fatal(err)
	}
}

// until reads what comes until done is true.
func (p *livePage) until(done func() bool) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 10*time.Second)
	defer cancel()
	for !done() {
		kind, data, err := p.conn.Read(ctx)
		if err != nil {
			p.t.Fatalf("read: %v; status %v, text %v, ended %v", err, p.status, p.text, p.ended)
		}
		if kind == websocket.MessageBinary {
			p.text[binary.BigEndian.Uint32(data)] += string(data[4:])
			continue
		}
		var note note
		if err := json.Unmarshal(data, &note, jsonopt.Read); err != nil {
			p.t.Fatal(err)
		}
		switch {
		case note.Stream == 0:
			p.beats++
		case note.Ended:
			p.ended[note.Stream] = true
		default:
			p.status[note.Stream] = note.Status
		}
	}
}

// liveRoutes has a stream that goes on until its request is over, and says on
// over when that is.
func liveRoutes(over chan string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/open", func(w http.ResponseWriter, r *http.Request) {
		stream, err := sse.New(w)
		if err != nil {
			panic(err)
		}
		_ = stream.Event("hello", []byte(r.URL.Query().Get("name")))
		<-r.Context().Done()
		over <- r.URL.Query().Get("name")
	})
	mux.HandleFunc("GET /api/text", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "all of it") })
	mux.HandleFunc("GET /api/none", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api/broken", func(http.ResponseWriter, *http.Request) { panic("it broke") })
	return mux
}

func TestLive_CarriesManyStreamsAndEndsEachByItself(t *testing.T) {
	over := make(chan string, 2)
	p := openLivePage(t, liveRoutes(over))
	p.say(`{"open":1,"path":"/api/open?name=a"}`)
	p.say(`{"open":2,"path":"/api/open?name=b"}`)
	p.say(`{"open":3,"path":"/api/text"}`)
	p.until(func() bool { return p.text[1] != "" && p.text[2] != "" && p.ended[3] })
	if p.text[1] != "event: hello\ndata: a\n\n" || p.text[2] != "event: hello\ndata: b\n\n" || p.text[3] != "all of it" {
		t.Errorf("text = %v", p.text)
	}

	p.say(`{"close":1}`)
	p.until(func() bool { return p.ended[1] })
	if got := <-over; got != "a" {
		t.Errorf("%s ended, want a", got)
	}
	if p.ended[2] {
		t.Error("b ended with a")
	}
	p.say(`{"open":1,"path":"/api/text"}`) // the number is free again
	p.until(func() bool { return strings.HasSuffix(p.text[1], "all of it") })
}

func TestLive_EndsTheRequestsOfAPageThatHasGone(t *testing.T) {
	over := make(chan string, 1)
	p := openLivePage(t, liveRoutes(over))
	p.say(`{"open":1,"path":"/api/open?name=a"}`)
	p.until(func() bool { return p.text[1] != "" })
	_ = p.conn.CloseNow()
	select {
	case <-over:
	case <-time.After(10 * time.Second):
		t.Fatal("the handler still waits")
	}
}

func TestLive_PassesOnHowARequestWasAnswered(t *testing.T) {
	p := openLivePage(t, liveRoutes(nil))
	for i, path := range []string{"/api/text", "/api/none", "/api/unknown", "/api/broken"} {
		p.say(fmt.Sprintf(`{"open":%d,"path":%q}`, i+1, path))
	}
	p.until(func() bool { return len(p.ended) == 4 })
	for number, want := range map[uint32]int{1: http.StatusOK, 2: http.StatusNoContent, 3: http.StatusNotFound} {
		if p.status[number] != want {
			t.Errorf("stream %d: status = %d, want %d", number, p.status[number], want)
		}
	}
}

func TestLive_AsksAsTheOneWhoOpenedTheConnection(t *testing.T) {
	type person struct{}
	seen := make(chan string, 1)
	routes := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		who, _ := r.Context().Value(person{}).(string)
		seen <- fmt.Sprint(who, " ", r.Method, " ", r.URL, " ", r.Header.Get("Cookie"), " ", r.Header.Get("Upgrade"))
	})
	address := serveLive(t, func(w http.ResponseWriter, r *http.Request) {
		Over(routes, anybody)(w, r.WithContext(context.WithValue(r.Context(), person{}, "ada")))
	})
	conn, _, err := websocket.Dial(t.Context(), address, &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {"session=1"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"open":1,"path":"/api/a?b=c"}`)); err != nil {
		t.Fatal(err)
	}
	if got := <-seen; got != "ada GET /api/a?b=c session=1 " {
		t.Errorf("asked as %q", got)
	}
}

func TestLive_RefusesAnotherSite(t *testing.T) {
	_, res, err := websocket.Dial(t.Context(), serveLive(t, Over(http.NotFoundHandler(), func(r *http.Request) bool { return r.Header.Get("Origin") == "" })), &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("a page of another site was answered with %v, %v", res, err)
	}
}

func TestLive_EndsAConnectionThatAsksForNonsense(t *testing.T) {
	for _, message := range []string{
		`no JSON`, `{"open":1,"path":"https://example.com/api/x"}`, `{"open":1,"path":"/metrics"}`, `{"open":0,"path":"/api/text"}`,
	} {
		p := openLivePage(t, liveRoutes(nil))
		p.say(message)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		if _, data, err := p.conn.Read(ctx); websocket.CloseStatus(err) < 0 {
			t.Errorf("%s was answered with %q, %v", message, data, err)
		}
		cancel()
	}
}

func TestLive_SaysThatItStillStands(t *testing.T) {
	before := constants.SSEKeepaliveInterval
	constants.SSEKeepaliveInterval = 10 * time.Millisecond
	t.Cleanup(func() { constants.SSEKeepaliveInterval = before })
	p := openLivePage(t, liveRoutes(nil))
	p.until(func() bool { return p.beats > 1 })
}
