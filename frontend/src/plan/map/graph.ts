// The specs and tasks of the workspace and how they depend on each other, as
// the page shows them.
import type { Graph as Answer, GraphEdge, GraphNode, Task } from '../../api/types';
import { TASK_STATUS, type Glyph } from '../../lib/labels';
import { SPEC_STATUS } from '../specStatus';
import type { useTaskActions } from '../../task/actions';
import { needsPerson } from '../../task/now';
import { SPEC_ACTIONS } from './specActions';

export interface Graph {
  nodes: GraphNode[];
  edges: GraphEdge[];
  /** The longest chain of nodes that wait for each other, by ID. */
  critical: string[];
  /** The nodes that wait for something open. */
  blocked: Set<string>;
}

type Find = (id: string) => Task | null | undefined;
type Actions = Pick<ReturnType<typeof useTaskActions>, 'main' | 'offered' | 'named'>;

/** The answer of the server, with a name for every node and routines told apart from tasks. */
export function graphOf(answer: Answer, find: Find): Graph {
  return {
    nodes: answer.nodes.map((node) => ({
      ...node,
      label: node.label || (node.kind === 'task' ? 'Untitled task' : node.ref),
      status: node.kind === 'task' && find(node.ref)?.kind === 'routine' ? 'routine' : node.status,
    })),
    edges: answer.edges,
    critical: answer.critical_path,
    blocked: new Set(answer.blocked),
  };
}

/** The part whose names have the words and whose states are not hidden. */
export function narrowed(graph: Graph, words: string, hidden: ReadonlySet<string>): Graph {
  const wanted = words.trim().toLowerCase();
  const nodes = graph.nodes.filter((n) => !hidden.has(n.status) && n.label.toLowerCase().includes(wanted));
  if (nodes.length === graph.nodes.length) return graph;
  const kept = new Set(nodes.map((n) => n.id));
  return {
    nodes,
    edges: graph.edges.filter((e) => kept.has(e.from) && kept.has(e.to)),
    critical: graph.critical.filter((id) => kept.has(id)),
    blocked: graph.blocked,
  };
}

/** Tells whether a line is between two that follow each other on the critical path. */
export function onPath({ critical }: Graph): (edge: GraphEdge) => boolean {
  const steps = new Set(critical.slice(1).map((id, i) => `${critical[i]}>${id}`));
  return ({ from, to }) => steps.has(`${from}>${to}`);
}

/** What a drawing of the graph has: only that needs a key. */
export function drawnIn(graph: Graph) {
  const isOnPath = onPath(graph);
  const lines = new Set(graph.edges.map((e) => (isOnPath(e) ? 'critical' : e.kind)));
  return {
    spec: graph.nodes.some((n) => n.kind === 'spec'), task: graph.nodes.some((n) => n.kind === 'task'), archived: graph.nodes.some((n) => n.archived),
    blocks: lines.has('spec_dep') || lines.has('task_dep'), contains: lines.has('containment'), dispatched: lines.has('dispatch'), critical: lines.has('critical'),
  };
}

/** What a node waits for, what waits for it, and what it is a part of. */
export function around(graph: Graph, id: string) {
  const byId = new Map(graph.nodes.map((n) => [n.id, n]));
  const pick = (own: 'from' | 'to', kinds: GraphEdge['kind'][]) => graph.edges
    .filter((e) => e[own] === id && kinds.includes(e.kind))
    .map((e) => byId.get(e[own === 'from' ? 'to' : 'from'])!).filter(Boolean);
  return [
    { label: 'Blocked by', nodes: pick('to', ['spec_dep', 'task_dep']) },
    { label: 'Blocks', nodes: pick('from', ['spec_dep', 'task_dep']) },
    { label: 'Parent', nodes: pick('to', ['containment']) },
    { label: 'Sub-specs', nodes: pick('from', ['containment']) },
    { label: 'Spec', nodes: pick('to', ['dispatch']) },
    { label: 'Task', nodes: pick('from', ['dispatch']) },
  ].filter((group) => group.nodes.length);
}

/** What a person can do to move the node forward, in a few words, or null. */
export function nextStep(node: GraphNode, graph: Graph, find: Find, actions: Actions): string | null {
  if (node.kind === 'spec') {
    const step = (['dispatch', 'validate'] as const).find((a) => node.available_actions?.includes(a));
    return step ? SPEC_ACTIONS[step].label : null;
  }
  const task = find(node.ref);
  if (!task || (task.status === 'backlog' && graph.blocked.has(node.id))) return null;
  // Work that leaves something open has no main step, and is still for the person.
  const action = actions.main(task) ?? (needsPerson(task) ? actions.offered(task)[0] : null);
  return action && actions.named(task, action).label;
}

/** What a person can go on with, tasks first. */
export function nextSteps(graph: Graph, find: Find, actions: Actions): { node: GraphNode; note: string }[] {
  return graph.nodes.flatMap((node) => {
    const note = nextStep(node, graph, find, actions);
    return note ? [{ node, note }] : [];
  }).sort((a, b) => Number(a.node.kind === 'spec') - Number(b.node.kind === 'spec'));
}

/** What a state is called and how it is marked, the same as in the list and on the board. */
export interface State {
  label: string;
  glyph: Glyph;
  share?: number;
}
/** Every state a node can be in, in the order in which work goes through them. */
const STATES = new Map<string, State>([...Object.entries(SPEC_STATUS), ...Object.entries(TASK_STATUS), ['routine', { label: 'Routine', glyph: 'ready' }]]);
export const stateOf = (status: string): State => STATES.get(status) ?? { label: status, glyph: 'todo' };

/** The states that occur, and how often. */
export function statesIn(graph: Graph) {
  const count = new Map<string, number>();
  for (const { status } of graph.nodes) count.set(status, (count.get(status) ?? 0) + 1);
  const order = [...STATES.keys()];
  return [...count].map(([status, nodes]) => ({ status, nodes, ...stateOf(status) }))
    .sort((a, b) => order.indexOf(a.status) - order.indexOf(b.status));
}
