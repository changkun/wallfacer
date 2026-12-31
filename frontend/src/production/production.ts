// What is wrong with the released app of the open workspace, as its sources say it. The
// server asks them.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import type { Production, ProductionError, ProductionSource } from '../api/types.gen';
import { t, tn } from '../i18n';
import { reasonIn } from '../inbox/said';
import { ago, capital, listed, sentences, shortAddress } from '../lib/format';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import type { Fact } from '../shipping/facts';
import { useResource } from '../ui/resource';
import { useProductionNews } from './news';

export type State = Production;
export type ErrorNote = ProductionError;
export type Source = ProductionSource;

export const useProductionStore = defineStore('production', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const news = useProductionNews();
  // A task that is for an error, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map(({ id, status }) => `${id}:${status}`).join());
  const now = useResource(
    (signal) => call('GET /production', { signal }),
    { reloadOn: [states, () => news.changes], forgetOn: [() => workspace.id] },
  );
  // Its parts are refs, which the store would take out.
  return { now: markRaw(now) };
});

/** "Sentry, acme", "website.example", "npm run errors" */
export function nameOf(source: Source): string {
  if (source.kind === 'address') return shortAddress(source.address ?? '');
  if (source.kind === 'command') return source.command ?? '';
  return ['Sentry', source.organization, source.project, source.environment].filter(Boolean).join(t(', '));
}

/** What an error is called: in its own words, and in those of the console for an address that is down. */
export const titleOf = ({ id, title }: ErrorNote['fault']) => (id.startsWith('down-') ? reasonIn(title) : title);

/** The addresses that do not answer. */
export function downOf(state: State): { note: ErrorNote; source: Source }[] {
  return state.errors.flatMap((note) => {
    const source = state.sources.find((s) => s.source.id === note.source)?.source;
    return source?.kind === 'address' ? { note, source } : [];
  });
}

/** The version or the task with which an error came: "since v0.8.0 of website" */
export function cameWith({ tag, repository, landing }: NonNullable<ErrorNote['since']>): string {
  if (!tag) return t('since “{0}”', landing);
  return repository ? t('since {0} of {1}', tag, repository) : t('since {0}', tag);
}

/** With what an error came: "since v0.8.0 of website, probably caused by “Weekly report”". Nothing when that is not known. */
export function originOf(note: ErrorNote): string {
  const { since, tasks, likely } = note;
  if (!since) return '';
  const came = cameWith(since);
  if (likely && since.landing !== tasks[0]?.title) return t('{0}, probably caused by “{1}”', came, tasks[0]!.title);
  return tasks.length > 1 ? tn(tasks.length, '{1}, with {0} task', '{1}, with {0} tasks', came) : came;
}

/** The task whose work can be taken back: the only one that can be the reason. */
export const culpritOf = ({ repair, tasks }: ErrorNote) => (!repair && tasks.length === 1 ? tasks[0] : undefined);

/** How an error stands. */
export function errorFact(note: ErrorNote, now: number): Fact {
  const { repair, aside, fault } = note;
  if (aside) return { dot: 'none', text: t('Ignored') };
  if (!repair) return { dot: 'err', text: capital(originOf(note)) || t('First {0}', ago(fault.first, now)) };
  const { tag } = repair;
  switch (repair.stage) {
    case 'in_work': return { dot: 'run', text: t('Being fixed in “{0}”', repair.task.title) };
    case 'landed': return { dot: 'warn', text: t('Fixed, not released yet') };
    case 'released': return { dot: 'run', text: tag ? t('Fixed in {0}, released {1}', tag, ago(repair.at, now)) : t('Fixed, released {0}', ago(repair.at, now)) };
    case 'gone': return { dot: 'ok', text: tag ? t('Not seen since {0}', tag) : t('Not seen since {0}', { as: 'time' }, ago(repair.at, now)) };
    case 'back': return { dot: 'err', text: tag ? t('Back after the fix in {0}', tag) : t('Back after the fix') };
  }
}

/** What there is to say while nothing is wrong. */
export function allIsWell(state: State): string {
  const down = downOf(state).map((d) => d.source);
  const answering = state.sources.filter((s) => s.source.kind === 'address' && s.known_at && !s.problem && !down.includes(s.source)).map((s) => nameOf(s.source));
  const others = state.sources.some((s) => s.source.kind !== 'address' && s.known_at);
  return sentences(answering.length ? tn(answering.length, '{1} is up.', '{1} are up.', listed(answering)) : '', others ? t('No new errors.') : '');
}
