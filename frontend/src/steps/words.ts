// Steps in a few words: the one that goes on, and many that are folded away.
import { t, tn } from '../i18n';
import type { AgentAction } from '../api/types.gen';
import type { ActivityRow } from './events';

type About = (what: string) => string;
const reading: About = (what) => t('Reading {0}', what);
const editing: About = (what) => t('Editing {0}', what);
/** What a tool does with what it is about. */
const DOING: Record<string, About> = {
  Read: reading, WebFetch: reading, Edit: editing, MultiEdit: editing, NotebookEdit: editing,
  Write: (what) => t('Writing {0}', what), LS: (what) => t('Listing {0}', what),
  Glob: (what) => t('Looking for {0}', what), Grep: (what) => t('Searching for {0}', what), WebSearch: (what) => t('Searching the web for {0}', what),
};

/** What a tool that runs does: "Reading token.go", "Run the tests". */
export function inWords(step: ActivityRow): string {
  const about = step.counted ? undefined : step.summary;
  if (!about) return t('Using {0}', step.label);
  // Beside a preview the words are those of the agent, and otherwise the command itself.
  if (step.label === 'Bash' && !step.preview) return t('Running {0}', about);
  return DOING[step.label]?.(about) ?? about;
}

/** What an agent at work does now, in the words of a step. */
export const actionInWords = ({ tool, on }: AgentAction): string => (tool ? inWords({ kind: 'tool', label: tool, summary: on }) : t('Thinking'));

const ON_FILES: Record<string, true> = { Read: true, Write: true, Edit: true, MultiEdit: true, NotebookEdit: true, LS: true };
/** The name of the file that an action is about, with the slash before it. It says more than the folders do where there is no room for both. */
export const fileOf = ({ tool = '', on = '' }: AgentAction): string | undefined => (ON_FILES[tool] ? /.(\/[^/]+)$/.exec(on)?.[1] : undefined);

const NAMED = 6;

/** "Read ×3, Edit, Bash" */
export function toolsOf(steps: ActivityRow[]): string {
  const tools = new Map<string, number>();
  for (const r of steps) if (r.kind === 'tool') tools.set(r.label, (tools.get(r.label) ?? 0) + 1);
  const names = [...tools].map(([name, n]) => (n > 1 ? `${name} ×${n}` : name));
  return (names.length > NAMED ? [...names.slice(0, NAMED), '…'] : names).join(t(', '));
}

/** "6 steps: Read ×3, Edit, Bash", for steps that are folded away. */
export function stepsInShort(steps: ActivityRow[]): string {
  const n = steps.filter((r) => r.kind === 'tool').length || steps.length;
  const [many, tools] = [tn(n, '{0} step', '{0} steps'), toolsOf(steps)];
  return tools ? t('{0}: {1}', many, tools) : many;
}
