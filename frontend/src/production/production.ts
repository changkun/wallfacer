// What is wrong with the released app of the open workspace, as its sources say it. The
// server asks them.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import type { Production, ProductionError, ProductionSource } from '../api/types.gen';
import { ago, capital, listed, plural, shortAddress } from '../lib/format';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import type { Fact } from '../shipping/facts';
import { useResource } from '../ui/resource';
import { useWaitingErrors } from './waiting';

export type State = Production;
export type ErrorNote = ProductionError;
export type Source = ProductionSource;

export const useProductionStore = defineStore('production', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const waiting = useWaitingErrors();
  // A task that is for an error, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}`).join());
  const now = useResource(
    (signal) => call('GET /production', { signal }),
    { reloadOn: [states, () => waiting.count], forgetOn: [() => workspace.id] },
  );
  // Its parts are refs, which the store would take out.
  return { now: markRaw(now) };
});

/** "Sentry, acme", "tally.example", "npm run errors" */
export function nameOf(source: Source): string {
  if (source.kind === 'address') return shortAddress(source.address ?? '');
  if (source.kind === 'command') return source.command ?? '';
  return ['Sentry', source.organization, source.project, source.environment].filter(Boolean).join(', ');
}

/** The addresses that do not answer. */
export function downOf(state: State): { note: ErrorNote; source: Source }[] {
  return state.errors.flatMap((note) => {
    const source = state.sources.find((s) => s.source.id === note.source)?.source;
    return source?.kind === 'address' ? { note, source } : [];
  });
}

const cameWith = ({ tag, repository, landing }: NonNullable<ErrorNote['since']>) => (tag ? `since ${tag}${repository ? ` of ${repository}` : ''}` : `since “${landing}”`);

/** With what an error came: "since v0.8.0 of tally, probably caused by “Weekly report”". Nothing when that is not known. */
export function originOf(note: ErrorNote): string {
  const { since, tasks, likely } = note;
  if (!since) return '';
  const came = cameWith(since);
  if (likely && since.landing !== tasks[0]?.title) return `${came}, probably caused by “${tasks[0]!.title}”`;
  return tasks.length > 1 ? `${came}, with ${plural(tasks.length, 'task')}` : came;
}

/** The same as the words before the links to the tasks: "Since v0.8.0, probably caused by". */
export function beforeTasks({ since, tasks, likely }: ErrorNote): string {
  if (!since) return '';
  if (!since.tag && since.landing === tasks[0]?.title) return 'Since';
  const came = capital(cameWith(since));
  return tasks.length ? `${came}, ${likely ? 'probably caused by' : 'with'}` : came;
}

/** Whether somebody has to do something about it: nobody works on it, or the repair did not help. */
export const waitsForMe = ({ repair, aside }: ErrorNote) => !aside && (!repair || repair.stage === 'back');

/** The task whose work can be taken back: the only one that can be the reason. */
export const culpritOf = ({ repair, tasks }: ErrorNote) => (!repair && tasks.length === 1 ? tasks[0] : undefined);

/** How an error stands. */
export function errorFact(note: ErrorNote, now: number): Fact {
  const { repair, aside, fault } = note;
  if (aside) return { dot: 'none', text: 'Ignored' };
  if (!repair) return { dot: 'err', text: capital(originOf(note)) || `First ${ago(fault.first, now)}` };
  const version = repair.tag ? ` in ${repair.tag}` : '';
  switch (repair.stage) {
    case 'in_work': return { dot: 'run', text: `Being fixed in “${repair.task.title}”` };
    case 'landed': return { dot: 'warn', text: 'Fixed, not released yet' };
    case 'released': return { dot: 'run', text: `Fixed${version}, released ${ago(repair.at, now)}` };
    case 'gone': return { dot: 'ok', text: `Not seen since ${repair.tag || ago(repair.at, now)}` };
    case 'back': return { dot: 'err', text: `Back after the fix${version}` };
  }
}

/** What there is to say while nothing is wrong. */
export function allIsWell(state: State): string {
  const down = downOf(state).map((d) => d.source);
  const answering = state.sources.filter((s) => s.source.kind === 'address' && s.known_at && !s.problem && !down.includes(s.source)).map((s) => nameOf(s.source));
  const others = state.sources.some((s) => s.source.kind !== 'address' && s.known_at);
  return [answering.length && `${listed(answering)} ${answering.length > 1 ? 'are' : 'is'} up.`, others && 'No new errors.'].filter(Boolean).join(' ');
}
