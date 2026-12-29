// The work of the map as one list, in the order in which it goes on: what runs, what waits for the
// person, what can begin, and below each of them what comes after it.
import type { Graph, Node } from './graph';

export interface Link {
  node: Node;
  /** The first of the chain that it is in, which waits for nothing. */
  first: string;
  /** What it waits for, as long as that is open. */
  after: Node[];
}

const rank = ({ state, part }: Node) => (part === 'done' ? 3 : state.glyph === 'run' ? 0 : part === 'waiting' ? 1 : 2);
const inOrder = (nodes: Iterable<Node>) => [...nodes].sort((a, b) => rank(a) - rank(b));

export function chainOf({ nodes, edges }: Graph): Link[] {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  // A spec whose task is under way is that task: one row, with the state that tells more.
  const does = new Map<string, Node>();
  for (const { from, to, kind } of edges) {
    const task = byId.get(to);
    if (kind === 'dispatch' && byId.get(from)?.part === 'open' && task && task.part !== 'done') does.set(from, task);
  }
  const rowOf = (id: string) => does.get(id) ?? byId.get(id);
  const rows = nodes.filter((n) => !does.has(n.id));

  const before = new Map(rows.map((n) => [n, new Set<Node>()]));
  const behind = new Map(rows.map((n) => [n, new Set<Node>()]));
  for (const { from, to, kind } of edges) {
    const [first, then] = [rowOf(from), rowOf(to)];
    if ((kind !== 'spec_dep' && kind !== 'task_dep') || !first || !then || first === then) continue;
    if (first.part === 'done' || then.part === 'done') continue; // it holds nothing up any more
    before.get(then)!.add(first);
    behind.get(first)!.add(then);
  }

  const links = new Map<Node, Link>();
  /** What waits for several is below the last of them. */
  function add(node: Node, first: string) {
    links.set(node, { node, first, after: [...before.get(node)!] });
    for (const next of inOrder(behind.get(node)!)) if (!links.has(next) && [...before.get(next)!].every((n) => links.has(n))) add(next, first);
  }
  for (const node of inOrder(rows)) if (!before.get(node)!.size) add(node, node.id);
  // Those that wait for each other in a circle have no first one.
  for (const node of inOrder(rows)) if (!links.has(node)) add(node, node.id);
  return [...links.values()];
}
