// Steps in a few words: the one that goes on, and many that are folded away.
import type { ActivityRow } from './events';
import { plural } from '../lib/format';

const DOING: Record<string, string> = {
  Read: 'Reading', Write: 'Writing', Edit: 'Editing', MultiEdit: 'Editing', NotebookEdit: 'Editing',
  Glob: 'Looking for', Grep: 'Searching for', LS: 'Listing', WebFetch: 'Reading', WebSearch: 'Searching the web for',
};

/** What a tool that runs does: "Reading token.go", "Run the tests". */
export function inWords(step: ActivityRow): string {
  // What is not a sentence or a name is the raw input.
  const about = step.summary && !/^[[{]/.test(step.summary) ? step.summary : '';
  if (!about) return `Using ${step.label}`;
  return DOING[step.label] ? `${DOING[step.label]} ${about}` : about;
}

const NAMED = 6;

/** "Read ×3, Edit, Bash" */
export function toolsOf(steps: ActivityRow[]): string {
  const tools = new Map<string, number>();
  for (const r of steps) if (r.kind === 'tool') tools.set(r.label, (tools.get(r.label) ?? 0) + 1);
  const names = [...tools].map(([name, n]) => (n > 1 ? `${name} ×${n}` : name));
  return (names.length > NAMED ? [...names.slice(0, NAMED), '…'] : names).join(', ');
}

/** "6 steps: Read ×3, Edit, Bash", for steps that are folded away. */
export function stepsInShort(steps: ActivityRow[]): string {
  const n = steps.filter((r) => r.kind === 'tool' || r.kind === 'thinking').length || steps.length;
  return [plural(n, 'step'), toolsOf(steps)].filter(Boolean).join(': ');
}
