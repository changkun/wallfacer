// What the board shows: the tasks of the workspace, and those of the team whose board it
// shows, in four columns, through the filter of the person.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { steady } from '../lib/steady';
import { ALL, useProjectsStore } from '../projects/projects';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { EVERYBODY, isOf, whoseChoices } from '../team/board';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import { loadBacklogSortMode, saveBacklogSortMode, sortBacklog, type BacklogSortMode } from './backlogSort';
import { orderAfter, type Column, type ColumnId } from './columns';
import { cardsOf, columnOf, found, onTeam, type Placed } from './placed';
import { parseFilter, tagFilter } from './taskFilter';

// The person can go on with their own, so these come first.
const byPlace = (a: Placed, b: Placed) => Number(!!a.team) - Number(!!b.team) || a.place - b.place || a.made - b.made;
const byOrder = (a: Placed, b: Placed) => a.place - b.place || a.made - b.made;
// The places of what the team shares and of the rest are not of one order.
const sharedFirst = (a: Placed, b: Placed) => Number(!onTeam(a)) - Number(!onTeam(b)) || byOrder(a, b);
const lastFirst = (a: Placed, b: Placed) => b.changed - a.changed;

export const useBoardStore = defineStore('board', () => {
  const tasks = useTaskStore();
  const team = useTeamStore();
  const projects = useProjectsStore();
  const view = computed(() => team.board?.view);

  const filter = ref('');
  const asked = computed(() => parseFilter(filter.value));

  /** Whose tasks there are on a board that a team shares. */
  const people = computed(() => (view.value ? whoseChoices(view.value) : []));
  const askedPerson = ref(EVERYBODY);
  // Whoever was chosen can go, and come back.
  const whose = computed({
    get: () => (people.value.some((p) => p.value === askedPerson.value) ? askedPerson.value : EVERYBODY),
    set: (person) => { askedPerson.value = person; },
  });
  /** Whether some tasks may be out of sight. */
  const filtered = computed(() => asked.value.words.length + asked.value.tags.length > 0 || whose.value !== EVERYBODY);
  function showAll() {
    filter.value = '';
    whose.value = EVERYBODY;
  }

  const sort = ref<BacklogSortMode>(loadBacklogSortMode());
  function setSort(mode: BacklogSortMode) {
    sort.value = mode;
    saveBacklogSortMode(mode);
  }

  // The order of a backlog that a team shares, from when the person has changed it until the server tells it.
  const dropped = ref<string[]>();
  watch(view, () => { dropped.value = undefined; });
  function backlogOf(cards: Placed[]): Placed[] {
    const { value: order } = dropped;
    if (order) return cards.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
    return sortBacklog(cards.sort(view.value ? sharedFirst : byOrder), sort.value);
  }

  /** The cards of every project, in their order. */
  const cards = computed<Record<ColumnId, Placed[]>>(() => {
    const of: Record<ColumnId, Placed[]> = { backlog: [], progress: [], waiting: [], done: [] };
    for (const card of cardsOf(tasks.tasks, view.value)) of[columnOf(card)].push(card);
    return { backlog: backlogOf(of.backlog), progress: of.progress.sort(byPlace), waiting: of.waiting.sort(byPlace), done: of.done.sort(lastFirst) };
  });
  // A project that somebody else has closed can have a task that nobody has finished.
  const inView = (card: Placed) => {
    const { project } = card.task ?? card.team;
    return projects.shows(project) || (projects.view === ALL && columnOf(card) !== 'done');
  };
  const columns = computed<Record<ColumnId, Column<Placed>>>(() => {
    const passes = (card: Placed) => found(card, asked.value, view.value) && isOf(card.team ?? { owner: view.value?.you ?? '' }, whose.value);
    const column = (id: ColumnId): Column<Placed> => {
      const all = cards.value[id].filter(inView);
      return { all, shown: all.filter(passes) };
    };
    return { backlog: column('backlog'), progress: column('progress'), waiting: column('waiting'), done: column('done') };
  });

  const moving = useAction(async (_id: string, move: () => Promise<unknown>) => {
    try {
      await move();
    } catch (e) {
      dropped.value = undefined;
      await tasks.refresh();
      throw e;
    }
  }, { failed: 'The task was not moved.', key: (id) => id });

  // What is only here has an order of its own, which the team does not know.
  const alone = (card: Placed) => !team.board || !onTeam(card);

  /**
   * Puts a card of the backlog where the person has dropped it, given what is shown in the
   * new order. That shows at once; the server is asked for the one step that makes it.
   */
  function drop(card: Placed, shown: readonly Placed[]): Promise<boolean> {
    const backlog = new Map(cards.value.backlog.map((c) => [c.id, c]));
    const order = orderAfter([...backlog.keys()], shown.map((c) => c.id), card.id);
    const before = order.slice(0, order.indexOf(card.id)).map((id) => backlog.get(id)!);
    const there = onTeam(card);
    if (team.board && there) {
      dropped.value = order;
      const after = before.findLast(onTeam);
      return moving.run(card.id, () => team.board!.ask.move(there, (after && onTeam(after)) ?? ''));
    }
    order.filter((id) => alone(backlog.get(id)!)).forEach((id, position) => tasks.patch(id, { position }));
    const after = before.findLast(alone)?.id ?? null;
    return moving.run(card.id, () => tasks.send(card.id, api<Task>('POST', inWorkspace(`/tasks/${card.id}/move`), { after })));
  }

  const first = steady(() => {
    const { backlog } = cards.value;
    return [backlog.find(alone), backlog.find((c) => !alone(c))].map((c) => c?.id);
  });
  /** Whether a card of the backlog can come before others, which the order by impact does not let the person decide. */
  const canMoveUp = (id: string) => sort.value === 'manual' && !first.value.includes(id);

  /** Moves a card of the backlog by so many places among those that are shown, up when it is negative. */
  function move(id: string, by: number, among = columns.value.backlog.shown): Promise<boolean> {
    const card = cards.value.backlog.find((c) => c.id === id);
    if (!card || sort.value !== 'manual' || moving.busy(id)) return Promise.resolve(false);
    const all = among.filter((c) => alone(c) === alone(card));
    const others = all.filter((c) => c !== card);
    const to = Math.max(0, Math.min(others.length, all.indexOf(card) + by));
    return all[to] === card ? Promise.resolve(false) : drop(card, others.toSpliced(to, 0, card));
  }
  /** Puts a card before all others, also those that the page hides: the automation knows no filter. */
  const moveToTop = (id: string) => move(id, -Infinity, cards.value.backlog);

  /** Filters by one tag, as the filter field takes it. */
  function filterByTag(tag: string) {
    filter.value = tagFilter(tag);
  }

  return { filter, asked, people, whose, filtered, showAll, sort, setSort, columns, drop, canMoveUp, move, moveToTop, filterByTag };
});
