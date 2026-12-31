// The hooks that a repository brings in its file, as a person reads them before they allow them.
import { FILES } from '../agents/agentForm';
import type { Workspace } from '../api/types';
import type { Hook, HookFile, HookMoment } from '../api/types.gen';
import { t } from '../i18n';
import { HOOK_MOMENT } from '../lib/labels';
import { minutes } from '../lib/format';
import { ownList } from './hooks';

export const HOOK_FILE = 'wallfacer.yaml';

/** What counts at a moment for a repository that has the file: its own list, or that an answer of the person is missing. */
export function fromFile(workspace: Workspace, file: HookFile | undefined, moment: HookMoment): Hook[] | 'asks' | undefined {
  if (!file || file.state === 'never' || ownList(workspace, file.folder, moment)) return undefined;
  if (!file.fault && !file.hooks[moment]) return undefined;
  return file.state === 'allowed' ? file.hooks[moment] : 'asks';
}

export interface Line {
  hook: Hook;
  /** What became of it since the version that was allowed last. */
  change?: 'added' | 'removed';
}
export interface Section {
  moment: HookMoment;
  lines: Line[];
}

const key = (hook: Hook) => JSON.stringify(Object.entries(hook).sort(([a], [b]) => (a < b ? -1 : 1)));

/** Both lists in one, in the order of the later. What is in both at another place is removed and added. */
function between(before: readonly Hook[], now: readonly Hook[]): Line[] {
  const [old, next] = [before.map(key), now.map(key)];
  // How many hooks the two have in common from a place in each on.
  const common = old.map(() => next.map(() => 0));
  const from = (i: number, j: number) => common[i]?.[j] ?? 0;
  for (let i = old.length - 1; i >= 0; i--) for (let j = next.length - 1; j >= 0; j--) common[i][j] = old[i] === next[j] ? from(i + 1, j + 1) + 1 : Math.max(from(i + 1, j), from(i, j + 1));
  const lines: Line[] = [];
  for (let i = 0, j = 0; i < old.length || j < next.length;) {
    if (i < old.length && old[i] === next[j]) {
      lines.push({ hook: now[j] });
      i++;
      j++;
    } else if (i < old.length && (j === next.length || from(i + 1, j) >= from(i, j + 1))) lines.push({ hook: before[i++], change: 'removed' });
    else lines.push({ hook: now[j++], change: 'added' });
  }
  return lines;
}

/** All that the file has run, by moment, and what is not as it was in the version that was allowed last. */
export function sectionsOf(file: HookFile): Section[] {
  const { before } = file;
  return (Object.keys(HOOK_MOMENT) as HookMoment[]).filter((m) => file.hooks[m] || before?.[m]).map((moment) => ({
    moment,
    lines: before && file.state === 'asks' ? between(before[moment] ?? [], file.hooks[moment] ?? []) : (file.hooks[moment] ?? []).map((hook) => ({ hook })),
  }));
}

const NAMES: Partial<Record<keyof Hook, string>> = {
  name: t('Name'), within: t('Working directory'), windows: t('Windows command'), again: t('Watched files'), minutes: t('Time limit'), changes: t('File access'), model: t('Model'),
  reviewers: t('Reviewers'), all: t('Unanimous'), rounds: t('Rounds'),
};
function wordOf(field: keyof Hook, value: Hook[keyof Hook]): string {
  if (field === 'minutes') return minutes(Number(value));
  if (field === 'changes') return FILES.find((f) => f.value === (value ? 'change' : 'read'))!.label;
  if (value === true) return t('Yes');
  return Array.isArray(value) ? value.map((one) => one || t('Auto')).join(t(', ')) : String(value);
}
/** All that a hook has beside its command. Nothing is left out, also not what this console does not know. */
export function factsOf(hook: Hook): { name: string; value: string }[] {
  const { run: _run, ask, review: _review, ...others } = hook;
  return Object.entries({ ...ask && { changes: false }, ...others }).map(([field, value]) => ({ name: NAMES[field as keyof Hook] ?? field, value: wordOf(field as keyof Hook, value) }));
}
