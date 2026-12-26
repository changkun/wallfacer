// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph

import (
	"cmp"
	"context"

	"latere.ai/x/topos"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
)

// FromFlow compiles a wallfacer flow + agents registry into a topos.Region via the
// canonical authored graph model: FromFlowGraph builds the ref-form graph.Graph,
// registryResolver swaps each ref for the inline spec reg holds, and ToRuntime
// lowers it. A wallfacer flow is a single region, so the lowered graph's one region
// is returned.
//
// The flow's first step becomes the region entry; the remaining steps become the
// ordered peer chain. The resolver maps each agents.Role onto the spec: the slug is
// the stable identity (so trace node ids are <session>/<slug>), Title/Description
// carry the role labels, PromptTmpl becomes the system prompt, and Capabilities
// become the permission scopes. A non-dynamic flow lowers to a deterministic pinned
// chain (Optional / RunInParallelWith hints are not expressed by the graph model); a
// dynamic flow lowers to Autonomy: Dynamic with the topology its coordination
// selects. Built-in roles leave PromptTmpl empty (they render through the prompts
// package); an empty system prompt is legal for every model and the headless path.
func FromFlow(f flow.Flow, reg *agents.Registry) (topos.Region, error) {
	authored, err := FromFlowGraph(f)
	if err != nil {
		return topos.Region{}, err
	}
	resolved, err := authored.Resolve(registryResolver(reg))
	if err != nil {
		return topos.Region{}, err
	}
	rt, err := resolved.ToRuntime()
	if err != nil {
		return topos.Region{}, err
	}
	return rt.Regions[0].Region, nil
}

// Work is what is given to agents.
type Work struct {
	ID     string // of the run; an agent of it is <ID>/<its name> in the trace
	Model  ModelConfig
	Prompt string
	Dir    string // where the tools of the agents work
	// Told gets what the agents do while they do it, one call at a time, and at the end a
	// Result. It must not block. May be nil.
	Told func(Event)
}

// RunAgent has one agent do the work, a region with a single node. Without a folder it has no
// tool and can only answer the prompt. A model without a credential is refused with
// ErrNoModelCredential before anything runs.
func RunAgent(ctx context.Context, w Work, name, systemPrompt string) (Result, error) {
	region := topos.Region{
		Entry:    topos.AgentSpec{Name: cmp.Or(name, "agent"), SystemPrompt: systemPrompt},
		Autonomy: topos.Pinned,
	}
	if w.Dir == "" {
		region.Entry.Tools = []string{} // nil would grant every tool, a shell among them
	}
	return w.run(ctx, region, flow.Flow{})
}

// RunFleet has the agents of an agentic flow do the work. They hand it to each other. See
// RunAgent for the rest.
func RunFleet(ctx context.Context, w Work, f flow.Flow, reg *agents.Registry) (Result, error) {
	region, err := FromFlow(f, reg)
	if err != nil {
		return Result{}, err
	}
	return w.run(ctx, region, f)
}

func (w Work) run(ctx context.Context, region topos.Region, f flow.Flow) (Result, error) {
	opts, err := runOptions(w.ID, w.Model, f)
	if err != nil {
		return Result{}, err
	}
	opts.Workdir = w.Dir
	watch := &watch{told: w.Told}
	opts.Observer = watch.see
	runner, err := NewRunner(opts)
	if err != nil {
		return Result{}, err
	}
	if err := watch.begin(w.Model.Model); err != nil {
		return Result{}, err
	}
	res, err := runner.Run(ctx, region, w.Prompt)
	if err != nil {
		return Result{}, err
	}
	if err := watch.end(res.Final); err != nil {
		return Result{}, err
	}
	return toResult(res), nil
}

// Result is the host-facing outcome of an agent-graph run. It mirrors
// topos.RunResult with topos-free types so a wallfacer package (e.g. the runner)
// can consume a run without importing topos and crossing the seam.
type Result struct {
	Final string
	Trace Trace
}

// Trace is the topos-free mirror of topos.Trace: the renderable run graph of
// nodes (agents) and edges (delegate / deliver / next). It marshals to the same
// JSON shape, so a host can persist it opaquely and a consumer can unmarshal it.
type Trace struct {
	Nodes []Node
	Edges []Edge
}

// Node mirrors topos.TraceNode.
type Node struct {
	ID      string
	Name    string
	Role    string
	Status  string
	Grants  []string
	Sandbox string
}

// Edge mirrors topos.TraceEdge (Kind is "delegate", "deliver", or "next").
type Edge struct {
	From string
	To   string
	Kind string
}

// toResult converts a topos.RunResult into the topos-free host Result.
func toResult(in topos.RunResult) Result {
	out := Result{Final: in.Final}
	out.Trace.Nodes = make([]Node, 0, len(in.Trace.Nodes))
	for _, n := range in.Trace.Nodes {
		out.Trace.Nodes = append(out.Trace.Nodes, Node{
			ID: n.ID, Name: n.Name, Role: n.Role, Status: string(n.Status),
			Grants: n.Grants, Sandbox: n.Sandbox,
		})
	}
	out.Trace.Edges = make([]Edge, 0, len(in.Trace.Edges))
	for _, e := range in.Trace.Edges {
		out.Trace.Edges = append(out.Trace.Edges, Edge{From: e.From, To: e.To, Kind: string(e.Kind)})
	}
	return out
}
