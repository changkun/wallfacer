// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/llmdialect/ir"
	"latere.ai/x/pkg/llmdialect/lux"
	"latere.ai/x/sdk-go/agents"
	"latere.ai/x/topos/session"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// platform is a stand-in for the agents at latere.ai. It has the rules of a conversation there: a
// message begins a turn, the agent rests at a call that waits for an approval until each of them is
// decided, and whoever reads along gets each entry once.
type platform struct {
	URL string

	mu      sync.Mutex
	changed *sync.Cond
	turns   [][]step           // of the next messages; without any the agent says that it is done
	refuses map[string]refusal // by the method and the end of the path
	talks   map[string]*talk
	calls   []string
	zone    string // that the last copy of the agent was made for
	drops   int    // how many times a stream still ends after the next entry
}

type refusal struct {
	status        int
	code, message string
}

// talk is one conversation.
type talk struct {
	log       []session.Event
	status    session.Status
	attended  bool
	machine   agents.Machine
	model     string
	policy    string
	left      []step
	waits     map[string]bool // for a decision
	decisions []string
}

// step is something that the agent does. It returns false when the agent rests with it.
type step func(*platform, *talk) bool

func says(text string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeAgentMessage, session.AgentMessage{Message: lux.Message{Role: ir.RoleAssistant, Blocks: []lux.Block{{Type: ir.BlockText, Text: text}}}})
		return true
	}
}

// helperSays is what an agent says that this one has started.
func helperSays(text string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "sub_1", session.TypeAgentMessage, session.AgentMessage{Message: lux.Message{Role: ir.RoleAssistant, Blocks: []lux.Block{{Type: ir.BlockText, Text: text}}}})
		return true
	}
}

// uses has the agent use a tool, with a verdict of the platform about it.
func uses(id, tool, verdict string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeAgentToolUse, session.AgentToolUse{ToolUseID: id, Name: tool, Input: []byte(`{"path":"a.txt"}`), Verdict: verdict})
		if verdict == "ask" {
			t.waits[id] = true
		}
		return true
	}
}

// asksFor has the agent ask for something that is no call of a tool, such as an address.
func asksFor(id string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeApprovalRequested, session.ApprovalRequested{ApprovalID: id, Verdict: "ask"})
		t.waits[id] = true
		return true
	}
}

// pauses has the agent wait until all that it has asked for is decided.
func pauses(p *platform, t *talk) bool {
	p.rest(t, session.StatusIdle, session.StopToolConfirmation)
	return false
}

func costs(in, out, micro int64) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeModelRequest, session.ModelRequest{Usage: &lux.Usage{InputTokens: in, OutputTokens: out}, CostUSDMicro: &micro})
		return true
	}
}

func fails(code, message string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeSessionError, session.SessionError{Code: code, Message: message, Detail: "a detail"})
		return rests(session.StopError)(p, t)
	}
}

func rests(why session.StopReason) step {
	return func(p *platform, t *talk) bool {
		p.rest(t, session.StatusIdle, why)
		t.left = nil
		return false
	}
}

func ends(why session.StopReason) step {
	return func(p *platform, t *talk) bool {
		p.rest(t, session.StatusEnded, why)
		return false
	}
}

func waitsForComputer(reason string) step {
	return func(p *platform, t *talk) bool {
		p.add(t, "", session.TypeMachineWaiting, session.SessionMachineWaiting{Reason: reason})
		return rests(session.StopMachineWaiting)(p, t)
	}
}

// works has the agent work until it is interrupted.
func works(*platform, *talk) bool { return false }

func servePlatform(t *testing.T, turns ...[]step) *platform {
	t.Helper()
	p := &platform{turns: turns, refuses: map[string]refusal{}, talks: map[string]*talk{}}
	p.changed = sync.NewCond(&p.mu)
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	p.URL = server.URL
	return p
}

// with has the test look at the platform, or change it.
func (p *platform) with(do func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	do()
	p.changed.Broadcast()
}

// until waits for something that the platform comes to.
func (p *platform) until(is func() bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for !is() {
		p.changed.Wait()
	}
}

func (p *platform) add(t *talk, helper string, kind session.Type, payload any) session.Event {
	e := must(session.NewEvent(kind, payload, time.Now()))
	id := ""
	if len(t.log) > 0 {
		id = t.log[0].SessionID
	}
	for name, one := range p.talks {
		if one == t {
			id = name
		}
	}
	e.SessionID, e.Seq, e.Subagent = id, uint64(len(t.log)+1), helper
	t.log = append(t.log, e)
	p.changed.Broadcast()
	return e
}

func (p *platform) rest(t *talk, status session.Status, why session.StopReason) {
	t.status = status
	p.add(t, "", session.TypeSessionStatus, session.SessionStatus{Status: status, StopReason: why})
}

// goOn has the agent do its next steps, until it rests.
func (p *platform) goOn(t *talk) {
	t.status = session.StatusRunning
	p.add(t, "", session.TypeSessionStatus, session.SessionStatus{Status: session.StatusRunning})
	for len(t.left) > 0 {
		next := t.left[0]
		t.left = t.left[1:]
		if !next(p, t) {
			return
		}
	}
	rests(session.StopEndTurn)(p, t)
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	call := r.Method + " " + path[strings.LastIndex(path, "/")+1:]
	if strings.HasPrefix(path, "/agents/sessions/ses_") && strings.Count(path, "/") == 3 {
		call = r.Method + " session"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, call)
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ey") {
		refuse(w, refusal{http.StatusUnauthorized, "unauthenticated", "Sign in."})
		return
	}
	if no, is := p.refuses[call]; is {
		refuse(w, no)
		return
	}
	switch call {
	case "PUT " + hostedAgent:
		p.zone = r.Header.Get("Latere-Time-Zone")
		_ = json.MarshalWrite(w, map[string]any{"id": hostedAgent, "version": 3, "model": "tier/thorough"}, jsonopt.Write)
	case "POST sessions":
		var ask struct {
			Agent    string         `json:"agent"`
			Message  string         `json:"message"`
			Attended bool           `json:"attended"`
			Machine  agents.Machine `json:"machine"`
		}
		read(r, &ask)
		if ask.Agent != hostedAgent || ask.Message != "" {
			refuse(w, refusal{http.StatusBadRequest, "invalid_request", fmt.Sprintf("the agent %q is told %q", ask.Agent, ask.Message)})
			return
		}
		id := fmt.Sprintf("ses_%026d", len(p.talks)+1)
		p.talks[id] = &talk{status: session.StatusIdle, attended: ask.Attended, machine: ask.Machine, waits: map[string]bool{}}
		p.tellOf(w, id)
	default:
		p.serveTalk(w, r, call, strings.Split(path, "/")[3])
	}
}

func (p *platform) serveTalk(w http.ResponseWriter, r *http.Request, call, id string) {
	t := p.talks[id]
	switch {
	case t == nil:
		refuse(w, refusal{http.StatusNotFound, "not_found", "There is no such session."})
	case call == "GET session":
		p.tellOf(w, id)
	case call == "GET stream":
		p.stream(w, r, t)
	case t.status == session.StatusEnded:
		refuse(w, refusal{http.StatusConflict, "session_ended", "The session has ended."})
	case call == "PATCH session":
		var change struct {
			Model  agents.Model `json:"model"`
			Policy struct {
				Mode string `json:"mode"`
			} `json:"policy"`
		}
		read(r, &change)
		t.model, t.policy = change.Model.Name, change.Policy.Mode
		p.tellOf(w, id)
	case call == "POST events":
		p.hear(w, r, t)
	default:
		http.NotFound(w, r)
	}
}

// hear takes what a program tells the agent.
func (p *platform) hear(w http.ResponseWriter, r *http.Request, t *talk) {
	var e struct {
		Type    session.Type `json:"type"`
		Payload struct {
			Content    []lux.Block `json:"content"`
			ToolUseID  string      `json:"tool_use_id"`
			ApprovalID string      `json:"approval_id"`
			Decision   string      `json:"decision"`
			Note       string      `json:"note"`
			Remember   string      `json:"remember"`
		} `json:"payload"`
	}
	read(r, &e)
	switch e.Type {
	case session.TypeUserMessage:
		added := p.add(t, "", e.Type, session.UserMessage{Content: e.Payload.Content})
		_ = json.MarshalWrite(w, added, jsonopt.Write)
		if t.status == session.StatusRunning {
			return // it is read later
		}
		clear(t.waits)
		if t.left = []step{says("Done.")}; len(p.turns) > 0 {
			t.left, p.turns = p.turns[0], p.turns[1:]
		}
		p.goOn(t)
	case session.TypeUserInterrupt:
		if t.status != session.StatusRunning {
			refuse(w, refusal{http.StatusConflict, "conflict", "The session is not running."})
			return
		}
		_ = json.MarshalWrite(w, p.add(t, "", e.Type, struct{}{}), jsonopt.Write)
		rests(session.StopInterrupted)(p, t)
	case session.TypeUserToolConfirmation:
		id := e.Payload.ToolUseID + e.Payload.ApprovalID
		if !t.waits[id] {
			refuse(w, refusal{http.StatusConflict, "conflict", "Nothing waits for this."})
			return
		}
		delete(t.waits, id)
		t.decisions = append(t.decisions, id+" "+e.Payload.Decision+e.Payload.Remember)
		_ = json.MarshalWrite(w, p.add(t, "", e.Type, session.UserToolConfirmation{ToolUseID: e.Payload.ToolUseID, Decision: e.Payload.Decision, Note: e.Payload.Note}), jsonopt.Write)
		if len(t.waits) == 0 {
			p.goOn(t)
		}
	}
}

// stream sends the entries from one on, and each new one, until the program is gone.
func (p *platform) stream(w http.ResponseWriter, r *http.Request, t *talk) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from_seq"))
	if after, err := strconv.Atoi(r.Header.Get("Last-Event-ID")); err == nil {
		from = after + 1
	}
	from = max(from, 1)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	gone := make(chan struct{})
	defer close(gone)
	go func() {
		select {
		case <-r.Context().Done():
			p.with(func() {})
		case <-gone:
		}
	}()
	for r.Context().Err() == nil {
		for ; from <= len(t.log); from++ {
			e := t.log[from-1]
			_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, e.Type, must(json.Marshal(e, jsonopt.Write)))
			if _ = http.NewResponseController(w).Flush(); p.drops > 0 {
				p.drops--
				return
			}
		}
		if t.status == session.StatusEnded {
			return
		}
		p.changed.Wait()
	}
}

func (p *platform) tellOf(w http.ResponseWriter, id string) {
	t := p.talks[id]
	_ = json.MarshalWrite(w, map[string]any{"id": id, "status": t.status, "last_seq": len(t.log), "attended": t.attended, "machine": t.machine}, jsonopt.Write)
}

func read(r *http.Request, into any) { _ = json.UnmarshalRead(r.Body, into, jsonopt.Read) }

func refuse(w http.ResponseWriter, no refusal) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(no.status)
	_ = json.MarshalWrite(w, map[string]any{"error": map[string]any{"code": no.code, "message": no.message}}, jsonopt.Write)
}
