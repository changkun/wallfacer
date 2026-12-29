// The specs and tasks of the workspace and how they depend on each other, as
// the page shows them.
import type { Graph as Answer, GraphEdge, GraphNode, SpecStatus, Task } from '../../api/types';
import { TASK_STATUS, type Glyph } from '../../lib/labels';
import { SPEC_STATUS } from '../specStatus';
import { mainActionFor, type TaskAction } from '../../task/actions';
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
/** What an action is called for a task. */
type Named = (task: Task, what: TaskAction) => { label: string };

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

/** What a node waits for, what waits for it, and what it is a part of. */
export function around(graph: Graph, id: string) {
  const byId = new Map(graph.nodes.map((n) => [n.id, n]));
  const pick = (own: 'from' | 'to', kinds: GraphEdge['kind'][]) => graph.edges
    .filter((e) => e[own] === id && kinds.includes(e.kind))
    .map((e) => byId.get(e[own === 'from' ? 'to' : 'from'])!).filter(Boolean);
  return [
    { label: 'Blocked by', nodes: pick('to', ['spec_dep', 'task_dep']) },
    { label: 'Blocks', nodes: pick('from', ['spec_dep', 'task_dep']) },
    { label: 'Part of', nodes: pick('to', ['containment']) },
    { label: 'Parts', nodes: pick('from', ['containment']) },
    { label: 'Created from', nodes: pick('to', ['dispatch']) },
    { label: 'Task', nodes: pick('from', ['dispatch']) },
  ].filter((group) => group.nodes.length);
}

/** What a person can do to move the node forward, in a few words, or null. */
export function nextStep(node: GraphNode, graph: Graph, find: Find, named: Named): string | null {
  if (node.kind === 'spec') {
    const step = (['dispatch', 'validate'] as const).find((a) => node.available_actions?.includes(a));
    return step ? SPEC_ACTIONS[step].label : null;
  }
  const task = find(node.ref);
  if (!task || (task.status === 'backlog' && graph.blocked.has(node.id))) return null;
  const action = mainActionFor(task);
  return action && named(task, action).label;
}

/** What a person can go on with, tasks first. */
export function nextSteps(graph: Graph, find: Find, named: Named): { node: GraphNode; note: string }[] {
  return graph.nodes.flatMap((node) => {
    const note = nextStep(node, graph, find, named);
    return note ? [{ node, note }] : [];
  }).sort((a, b) => Number(a.node.kind === 'spec') - Number(b.node.kind === 'spec'));
}

const SPEC_COLORS: Record<SpecStatus, string> = {
  vague: 'color-mix(in srgb, var(--ink-4) 45%, var(--bg))',
  drafted: 'var(--ink-3)',
  validated: 'var(--purple)',
  testing: 'color-mix(in srgb, var(--purple) 50%, var(--run))',
  complete: 'color-mix(in srgb, var(--ok) 65%, var(--run))',
  stale: 'color-mix(in srgb, var(--err) 55%, var(--warn))',
  archived: 'var(--ink-4)',
};
const TASK_COLORS: Record<Task['status'], string> = {
  backlog: 'var(--ink-4)',
  in_progress: 'var(--run)',
  committing: 'color-mix(in srgb, var(--run) 55%, var(--bg))',
  waiting: 'var(--warn)',
  failed: 'var(--err)',
  done: 'var(--ok)',
  cancelled: 'color-mix(in srgb, var(--ink-4) 55%, var(--bg))',
};
/** Every state a node can be in, in the order in which work goes through them. */
const STATES = new Map<string, { label: string; color: string; glyph: Glyph; share?: number }>([
  ...Object.entries(SPEC_COLORS).map(([status, color]) => [status, { ...SPEC_STATUS[status as SpecStatus], color }] as const),
  ...Object.entries(TASK_COLORS).map(([status, color]) => [status, { ...TASK_STATUS[status as Task['status']], color }] as const),
  ['routine', { label: 'Routine', glyph: 'ready', color: 'color-mix(in srgb, var(--run) 45%, var(--ink-4))' }],
]);

export const stateOf = (status: string) => STATES.get(status) ?? { label: status, glyph: 'todo', color: 'var(--ink-4)' };

/** The states that occur, and how often. */
export function statesIn(graph: Graph) {
  const count = new Map<string, number>();
  for (const { status } of graph.nodes) count.set(status, (count.get(status) ?? 0) + 1);
  const order = [...STATES.keys()];
  return [...count].map(([status, nodes]) => ({ status, nodes, ...stateOf(status) }))
    .sort((a, b) => order.indexOf(a.status) - order.indexOf(b.status));
}
