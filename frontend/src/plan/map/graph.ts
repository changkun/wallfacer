// The specs and tasks of the workspace and how they depend on each other, as the map shows them.
import type { Graph as Answer, GraphEdge, GraphNode } from '../../api/types';
import { TASK_STATUS, type Glyph } from '../../lib/labels';
import { SPEC_STATUS } from '../specStatus';

/** What a person can choose to see: what goes on by itself, what waits for them, and what is over. */
export type Part = 'open' | 'waiting' | 'done';

/** What a state is called and how it is marked, the same as in the list and on the board. */
export interface State {
  label: string;
  glyph: Glyph;
  share?: number;
}
export interface Node extends GraphNode {
  state: State;
  part: Part;
}
export interface Graph {
  nodes: Node[];
  edges: GraphEdge[];
  /** The nodes that wait for something open. */
  blocked: Set<string>;
}

/** What the console knows of a node besides the answer of the server. */
export interface Known {
  /** Its status as every other page has it, where that is another one. */
  status?: string;
  /** It goes no further without the person. */
  waits: boolean;
}

const STATES = new Map<string, State>([...Object.entries(SPEC_STATUS), ...Object.entries(TASK_STATUS), ['routine', { label: 'Routine', glyph: 'ready' }]]);
const stateOf = (status: string): State => STATES.get(status) ?? { label: status, glyph: 'todo' };
const OVER = new Set(['complete', 'done', 'cancelled', 'archived']);

/** The answer of the server, with a name, a state and a part for every node. */
export function graphOf(answer: Answer, know: (node: GraphNode) => Known): Graph {
  return {
    nodes: answer.nodes.map((node) => {
      const { status = node.status, waits } = know(node);
      return {
        ...node,
        status,
        label: node.label || (node.kind === 'task' ? 'Untitled task' : node.ref),
        state: stateOf(status),
        part: node.archived || OVER.has(status) ? 'done' : waits ? 'waiting' : 'open',
      };
    }),
    edges: answer.edges,
    blocked: new Set(answer.blocked),
  };
}

/** Those of the parts that are shown whose names have the words. */
export function narrowed(graph: Graph, words: string, parts: ReadonlySet<Part>): Graph {
  const wanted = words.trim().toLowerCase();
  const nodes = graph.nodes.filter((n) => parts.has(n.part) && n.label.toLowerCase().includes(wanted));
  if (nodes.length === graph.nodes.length) return graph;
  const kept = new Set(nodes.map((n) => n.id));
  return { nodes, edges: graph.edges.filter((e) => kept.has(e.from) && kept.has(e.to)), blocked: graph.blocked };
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
