// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeCall struct {
	slug   string
	prompt string
}

type fakeCrew struct {
	mu      sync.Mutex
	calls   []fakeCall
	results map[string]string
	errs    map[string]error
	// hooks fires after recording the call; tests use it to
	// observe concurrency or inject delays.
	hooks map[string]func(ctx context.Context)

	stages int   // how many are done
	end    error // what the first StageDone returns
}

func (f *fakeCrew) StageDone() error {
	f.stages++
	return f.end
}

func newFakeCrew() *fakeCrew {
	return &fakeCrew{
		results: map[string]string{},
		errs:    map[string]error{},
		hooks:   map[string]func(context.Context){},
	}
}

func (f *fakeCrew) RunStep(ctx context.Context, step Step, prompt string) (string, error) {
	slug := step.AgentSlug
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{slug: slug, prompt: prompt})
	hook := f.hooks[slug]
	f.mu.Unlock()
	if hook != nil {
		hook(ctx)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := f.errs[slug]; err != nil {
		return "", err
	}
	return f.results[slug], nil
}

func (f *fakeCrew) callSlugs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c.slug
	}
	return out
}

func (f *fakeCrew) promptFor(slug string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.slug == slug {
			return c.prompt
		}
	}
	return ""
}

func TestExecute_InputFromThreading(t *testing.T) {
	f := Flow{Steps: []Step{
		{AgentSlug: "a"},
		{AgentSlug: "b", InputFrom: "a"},
	}}
	l := newFakeCrew()
	l.results["a"] = "refined prompt"
	if err := Execute(context.Background(), f, "original", l); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := l.promptFor("a"); got != "original" {
		t.Errorf("step a prompt: got %q want %q", got, "original")
	}
	if got := l.promptFor("b"); got != "refined prompt" {
		t.Errorf("step b prompt: got %q want %q", got, "refined prompt")
	}
}

func TestExecute_ParallelSiblings_RunConcurrently(t *testing.T) {
	// Three-way mutual-ref shape, matching the "implement" flow's
	// terminal triple. The transitive closure must collapse this
	// into a single group.
	f := Flow{Steps: []Step{
		{AgentSlug: "x", RunInParallelWith: []string{"y", "z"}},
		{AgentSlug: "y", RunInParallelWith: []string{"x", "z"}},
		{AgentSlug: "z", RunInParallelWith: []string{"x", "y"}},
	}}
	l := newFakeCrew()

	var inflight atomic.Int32
	var peak atomic.Int32
	barrier := make(chan struct{})
	var once sync.Once
	releaseOnReady := func(ctx context.Context) {
		n := inflight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		if n == 3 {
			once.Do(func() { close(barrier) })
		}
		select {
		case <-barrier:
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
		inflight.Add(-1)
	}
	l.hooks["x"] = releaseOnReady
	l.hooks["y"] = releaseOnReady
	l.hooks["z"] = releaseOnReady

	if err := Execute(context.Background(), f, "go", l); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := peak.Load(); got != 3 {
		t.Fatalf("peak in-flight: got %d want 3 (siblings did not run concurrently)", got)
	}
	if len(l.callSlugs()) != 3 {
		t.Fatalf("expected 3 calls, got %v", l.callSlugs())
	}
}

func TestExecute_MandatoryStepError_StopsChain(t *testing.T) {
	f := Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}, {AgentSlug: "c"}}}
	l := newFakeCrew()
	boom := errors.New("boom")
	l.errs["b"] = boom
	err := Execute(context.Background(), f, "go", l)
	if err == nil || !errors.Is(err, boom) {
		t.Fatalf("Execute err: got %v want wrap of %v", err, boom)
	}
	got := l.callSlugs()
	want := []string{"a", "b"}
	if len(got) != len(want) {
		t.Fatalf("calls: got %v want %v (c must not run)", got, want)
	}
}

func TestExecute_OptionalStepError_Continues(t *testing.T) {
	f := Flow{Steps: []Step{
		{AgentSlug: "a", Optional: true},
		{AgentSlug: "b"},
	}}
	l := newFakeCrew()
	l.errs["a"] = errors.New("skip-me")
	if err := Execute(context.Background(), f, "go", l); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got := l.callSlugs()
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("calls: got %v want [a b]", got)
	}
}

func TestExecute_CancellationAbortsInFlight(t *testing.T) {
	f := Flow{Steps: []Step{
		{AgentSlug: "x", RunInParallelWith: []string{"y"}},
		{AgentSlug: "y", RunInParallelWith: []string{"x"}},
	}}
	l := newFakeCrew()

	ctx, cancel := context.WithCancel(context.Background())
	l.hooks["x"] = func(c context.Context) {
		cancel()
		select {
		case <-c.Done():
		case <-time.After(time.Second):
			t.Error("x: ctx not cancelled")
		}
	}
	l.hooks["y"] = func(c context.Context) {
		select {
		case <-c.Done():
		case <-time.After(time.Second):
			t.Error("y: ctx not cancelled")
		}
	}
	err := Execute(ctx, f, "go", l)
	if err == nil {
		t.Fatalf("Execute: expected error on cancellation, got nil")
	}
}

func TestExecute_FlowSnapshotIsStable(t *testing.T) {
	// The engine must deep-copy Flow at entry so mutating the
	// caller-held Flow mid-execution doesn't change what runs.
	started := make(chan struct{})
	block := make(chan struct{})
	l := newFakeCrew()
	l.hooks["a"] = func(ctx context.Context) {
		close(started)
		select {
		case <-block:
		case <-ctx.Done():
		}
	}
	l.hooks["b"] = func(context.Context) {}

	f := Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}}}
	done := make(chan error, 1)
	go func() { done <- Execute(context.Background(), f, "go", l) }()

	// Wait until the engine is past cloneFlow (i.e. already
	// dispatching step "a"), then mutate the caller's Flow.
	<-started
	f.Steps[1].AgentSlug = "mutated"
	close(block)

	if err := <-done; err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got := l.callSlugs()
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("calls: got %v want [a b] (engine observed caller mutation)", got)
	}
}

// TestExecute_StageDone checks that the crew hears of every stage, also of one
// whose optional step failed, and that it can end the run there.
func TestExecute_StageDone(t *testing.T) {
	f := Flow{Steps: []Step{
		{AgentSlug: "a", Optional: true},
		{AgentSlug: "b", RunInParallelWith: []string{"c"}},
		{AgentSlug: "c", RunInParallelWith: []string{"b"}},
	}}
	l := newFakeCrew()
	l.errs["a"] = errors.New("skip-me")
	if err := Execute(context.Background(), f, "go", l); err != nil || l.stages != 2 {
		t.Errorf("%d stages done, error %v, want 2 and none", l.stages, err)
	}
	l = newFakeCrew()
	l.errs["a"], l.end = errors.New("skip-me"), errors.New("enough")
	if err := Execute(context.Background(), f, "go", l); !errors.Is(err, l.end) || len(l.callSlugs()) != 1 {
		t.Errorf("error %v after %v, want the crew's after a", err, l.callSlugs())
	}
}

// TestExecute_NoAnswerToPassOn checks a step whose input step has no answer: it
// gets the prompt of the run.
func TestExecute_NoAnswerToPassOn(t *testing.T) {
	f := Flow{Steps: []Step{{AgentSlug: "a", Optional: true}, {AgentSlug: "b", InputFrom: "a"}}}
	for _, failed := range []error{nil, errors.New("skip-me")} {
		l := newFakeCrew()
		l.errs["a"] = failed
		if err := Execute(context.Background(), f, "go", l); err != nil || l.promptFor("b") != "go" {
			t.Errorf("a ended with %v: b got %q, error %v", failed, l.promptFor("b"), err)
		}
	}
}

// TestExecute_TimeUpInTheLastStage checks that a run whose time is up does not
// count as finished because its last step was optional.
func TestExecute_TimeUpInTheLastStage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	l := newFakeCrew()
	l.hooks["a"] = func(context.Context) { cancel() }
	f := Flow{Steps: []Step{{AgentSlug: "a", Optional: true}}}
	if err := Execute(ctx, f, "go", l); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the cancellation", err)
	}
}

// TestExecute_AStepBreaksDown checks that a panic in a step is an error of the
// run, also when others run beside it.
func TestExecute_AStepBreaksDown(t *testing.T) {
	l := newFakeCrew()
	l.hooks["b"] = func(context.Context) { panic("out of paper") }
	f := Flow{Steps: []Step{{AgentSlug: "a", RunInParallelWith: []string{"b"}}, {AgentSlug: "b"}}}
	if err := Execute(context.Background(), f, "go", l); err == nil || !strings.Contains(err.Error(), "out of paper") {
		t.Errorf("error = %v, want the panic", err)
	}
}
