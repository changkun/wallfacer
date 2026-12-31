// Where the work of a project is: what waits for the person, what is done now, what begins later,
// and what has landed since the last release. Each task is in one place, and one that is over for longer
// is in none.
import { computed } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import type { ChangeSize, Task } from '../api/types';
import { cardsOf, columnOf, type Placed } from '../board/placed';
import { t, tn } from '../i18n';
import { standing, waitsForHost } from '../landing/line';
import { instant, nearTime, sinceDay, wholeMinutes } from '../lib/format';
import { TASK_STATUS, type Glyph, type Tone } from '../lib/labels';
import { SHIPPING, taskLink } from '../lib/links';
import { steady } from '../lib/steady';
import { isWorking } from '../lib/taskStatus';
import { useNow } from '../lib/useNow';
import { nextRun, whenText } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { releases } from '../shipping/answer';
import type { Repository } from '../shipping/facts';
import { useShippingStore } from '../shipping/state';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAgentsStore } from '../stores/agents';
import { useTaskStore } from '../stores/tasks';
import { taskName, useDependencies, useKnownDependencies } from '../task/dependencies';
import { doingNow, needsPerson, partsGoOn, reasonOf, type Doing } from '../task/now';
import { notesOf } from '../task/notes';
import { landedIn, takenBackBy } from '../task/takeBack';
import { titleOf } from '../team/board';
import { whoHas } from '../team/here';
import { teamTaskLink, useTeamStore } from '../team/team';
import { stateOf } from '../task/state';

/** One line of a list: what it is, and beside it the one thing to know of it. */
export interface Line {
  id: string;
  name: string;
  to: RouteLocationRaw;
  glyph: Glyph;
  /** In place of the usual word for the glyph. */
  state?: string;
  beside: string;
  /** What is done with it now, which stands before that. */
  doing?: Doing;
  title?: string;
  tone?: Tone;
  /** What is done before the line is opened. */
  before?: () => void;
}

/** One that waits for the person. A task of the team that is on another computer has no steps here. */
export interface Asking extends Line {
  task?: Task;
}

/** What has landed in a repository, or in all that make no releases. */
export interface Landed {
  id: string;
  lines: Line[];
  /** The one that the next release is made of, where a person makes it. */
  repository?: Repository;
  /** There is more than the page has. */
  more?: boolean;
}

export interface LastRelease { id: string; repository: string; tag: string; at: string; live: boolean; to: RouteLocationRaw }

type Place = 'waiting' | 'going' | 'later' | 'done' | 'away';

const WEEK = 7 * 24 * 3600_000;
const STEP = 10_000;
const byAge = (a: Placed, b: Placed) => a.made - b.made;
const latestFirst = (a: Placed, b: Placed) => b.changed - a.changed;
const inOrder = (a: Placed, b: Placed) => Number(a.task?.kind === 'routine') - Number(b.task?.kind === 'routine') || a.place - b.place || byAge(a, b);

export function placeOf(card: Placed, you: string): Place {
  const { task, team } = card;
  if ((task ?? team).status === 'cancelled') return 'away';
  if (task?.kind === 'routine') return 'later';
  if (task ? needsPerson(task) : team.needs_person && team.owner === you) return 'waiting';
  // What waits for somebody or something else goes on without the person.
  return ({ backlog: 'later', progress: 'going', waiting: 'going', done: 'done' } as const)[columnOf(card)];
}

/** When its work has landed, or else when it was over. */
const overAt = ({ task, changed }: Placed) => instant(task?.merges?.at(-1)?.at) || changed;

export type ProjectWork = ReturnType<typeof useProjectWork>;

export function useProjectWork(project: () => string, sizeOf: (id: string) => ChangeSize | undefined) {
  const tasks = useTaskStore();
  const agents = useAgentsStore();
  const team = useTeamStore();
  const shipping = useShippingStore();
  const workspace = useOpenWorkspaceStore();
  const rules = useRulesStore();
  const waitsFor = useDependencies();
  const clock = useNow();
  // The lists say minutes and days, and are not made anew each second. It is never before what has happened.
  const now = computed(() => Math.ceil(clock.value / STEP) * STEP);

  const view = computed(() => team.board?.view);
  const isOurs = (of: string | undefined) => (of ?? '') === project();
  const cards = computed(() => cardsOf(tasks.tasks, view.value).filter((c) => isOurs((c.task ?? c.team).project)));
  const at = computed(() => {
    const places: Record<Place, Placed[]> = { waiting: [], going: [], later: [], done: [], away: [] };
    for (const card of cards.value) places[placeOf(card, view.value?.you ?? '')].push(card);
    return places;
  });

  const lineOf = ({ id, task, team: theirs }: Placed): Line => ({
    id, name: task ? taskName(task) : theirs!.title, glyph: (task ? stateOf(task) : TASK_STATUS[theirs!.status]).glyph,
    to: task ? taskLink(id) : teamTaskLink(id), beside: '',
  });
  const ownerOf = ({ team: theirs }: Placed) => (theirs?.owner && view.value ? titleOf(view.value, theirs.owner) : '');

  const waiting = computed<Asking[]>(() => [...at.value.waiting].sort(latestFirst).map((card) => {
    const { task } = card;
    if (!task) return { ...lineOf(card), beside: t('On another computer') };
    const { text, title, tone } = reasonOf(task, now.value, workspace.state?.workspace.turns_alone ?? 0, sizeOf(task.id));
    return { ...lineOf(card), task, beside: text, title, tone };
  }));

  /** What is done with a task now, and for how long. */
  function going(task: Task): Partial<Line> {
    if (partsGoOn(task)) return { glyph: 'run', beside: tn(task.parts!.all ?? 0, '{1} of {0} part', '{1} of {0} parts', task.parts!.done ?? 0) };
    if (task.status === 'committing') return { beside: standing(task).text };
    if (isWorking(task)) {
      const doing = doingNow(task, agents.actions.get(task.id));
      const beside = wholeMinutes(Math.max(0, now.value - instant(doing.since)));
      // Without a step that has a name it says no more than the heading.
      return doing.text === TASK_STATUS.in_progress.label ? { beside } : { beside, doing, title: [doing.whole ?? doing.text, doing.title].filter(Boolean).join('\n') };
    }
    const rests = { glyph: 'part', state: TASK_STATUS.waiting.label } as const;
    if (task.shared?.left) return { ...rests, beside: whoHas(task, team) || t('No longer yours') };
    const notes = notesOf(task, { now: now.value, dependencies: [], pull: shipping.pullOf(task.id) });
    const note = notes.findLast((n) => (waitsForHost(task) ? n.check : n.tone === 'neutral')) ?? notes.at(-1);
    return { ...rests, beside: note?.text ?? '', title: note?.title };
  }
  const inProgress = computed(() => [...at.value.going].sort(byAge).map((card) => ({ ...lineOf(card), ...(card.task ? going(card.task) : { beside: ownerOf(card) }) })));

  /** After what a task begins, or when. */
  function begins(task: Task): Partial<Line> {
    const idleBy = rules.against('autoimplement');
    if (task.kind === 'routine') {
      const next = instant(task.routine_next_run);
      const isKnown = task.routine_enabled && !idleBy && next > now.value;
      return { glyph: 'ready', state: t('Routine'), beside: isKnown ? nearTime(next, now.value) : task.routine_enabled && idleBy ? t('Manual only') : nextRun(task, now.value, idleBy), title: whenText(task, now.value, idleBy) };
    }
    if (task.shared?.left) return { beside: whoHas(task, team) || t('No longer yours') };
    const [note] = notesOf(task, { now: now.value, dependencies: waitsFor(task), implement: workspace.state?.automation.autoimplement, idleBy });
    if (!note) return {};
    const { names, text, title, tone } = note;
    if (names) return { beside: names.length > 1 ? t('After {0} tasks', names.length) : t('After {0}', names[0]), title: names.join(t(', ')) };
    const starts = instant(task.scheduled_at);
    return note.start && tone === 'neutral' && starts > now.value ? { beside: nearTime(starts, now.value), title: text } : { beside: text, title, tone };
  }
  const awaited = steady(() => at.value.later.flatMap(({ task }) => task?.depends_on ?? []));
  useKnownDependencies(() => awaited.value);
  const later = computed(() => [...at.value.later].sort(inOrder).map((card) => ({ ...lineOf(card), ...(card.task ? begins(card.task) : { beside: ownerOf(card) }) })));

  // --- What has landed --------------------------------------------------------------

  const repositories = computed(() => shipping.page.data.value?.repositories.filter(releases) ?? []);
  function doneLine(card: Placed): Line {
    const undone = card.task && takenBackBy(card.task, tasks.takingBack);
    return { ...lineOf(card), beside: undone ? (undone.status === 'done' ? t('Reverted') : t('Reverting')) : sinceDay(overAt(card), now.value) };
  }
  /** The tasks whose work waits in a repository for its next release, each once, with its last change. */
  function notReleased(r: Repository): Line[] {
    const lines = new Map<string, Line>();
    for (const { task, at: landed } of r.waiting) {
      if (!task || lines.has(task.id)) continue;
      const here = tasks.find(task.id);
      // One that was moved since is in its new project, whatever the answer had.
      if (!isOurs(here ? here.project : task.project)) continue;
      const undone = here && takenBackBy(here, tasks.takingBack);
      lines.set(task.id, {
        id: task.id, name: here ? taskName(here) : task.title, to: taskLink(task.id), glyph: 'merged',
        beside: undone ? (undone.status === 'done' ? t('Reverted') : t('Reverting')) : sinceDay(landed, now.value),
      });
    }
    return [...lines.values()];
  }
  const isRecent = (card: Placed) => now.value - overAt(card) < WEEK;
  /** Those of the last days whose work is in no repository with releases, by whether it has landed at all. */
  const unreleased = computed(() => {
    const folders = new Set(repositories.value.map((r) => r.folder));
    const recent = [...at.value.done].filter(isRecent).sort((a, b) => overAt(b) - overAt(a)).map((card) => ({ card, places: card.task ? landedIn(card.task) : [] }));
    return {
      landed: recent.filter(({ places }) => places.length && !places.some((folder) => folders.has(folder))).map(({ card }) => doneLine(card)),
      done: recent.filter(({ places }) => !places.length).map(({ card }) => doneLine(card)),
    };
  });
  const merged = computed<Landed[]>(() => [
    ...repositories.value.map((r) => ({ id: r.folder, lines: notReleased(r), repository: r, more: !!r.waiting_next })),
    { id: '', lines: unreleased.value.landed },
  ].filter((g) => g.lines.length));
  const done = computed(() => unreleased.value.done);

  /** The newest release of each repository that has work of the project, or of the only one there is. */
  const released = computed<LastRelease[]>(() => {
    const touched = new Set(cards.value.flatMap(({ task }) => (task ? [...landedIn(task), ...Object.keys(task.worktree_paths ?? {})] : [])));
    return repositories.value.flatMap((r) => {
      const [last] = r.releases;
      const isPart = repositories.value.length === 1 || touched.has(r.folder) || merged.value.some((g) => g.id === r.folder);
      return last && isPart ? [{ id: r.folder, repository: r.name, tag: last.tag, at: last.at, live: !!last.live, to: { path: SHIPPING, query: { repository: r.name, tab: 'releases' } } }] : [];
    });
  });

  return {
    cards, waiting, inProgress, later, merged, done, released,
    /** The page Shipping has not answered yet, or cannot. */
    shipping: shipping.page,
    severalRepositories: computed(() => repositories.value.length > 1),
  };
}
