// What the board shows: the tasks of the workspace, and those of the team whose board it
// shows, in four columns, through the filter of the person.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { steady } from '../lib/steady';
import { getStored, removeStored } from '../lib/storage';
import { useMedia } from '../lib/useSize';
import { modelOfTask } from '../models/models';
import { ALL, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { EVERYBODY, isOf, whoseChoices } from '../team/board';
import { useTeamStore } from '../team/team';
import { useDisplay } from '../stores/display';
import { useAction } from '../ui/action';
import type { Column } from '../ui/groups';
import { orderAfter, type ColumnId } from './columns';
import { differ } from './facts';
import { ONE_COLUMN } from './folding';
import { ordered } from './order';
import { cardsOf, columnOf, found, onTeam, type Placed } from './placed';
import { labelTag } from './tagBadge';
import { parseFilter, tagFilter } from './taskFilter';
import { STANDARD, VALUES, type BoardView, type GroupBy } from './view';

// The person can go on with their own, so these come first.
const byPlace = (a: Placed, b: Placed) => Number(!!a.team) - Number(!!b.team) || a.place - b.place || a.made - b.made;
const byOrder = (a: Placed, b: Placed) => a.place - b.place || a.made - b.made;
// The places of what the team shares and of the rest are not of one order.
const sharedFirst = (a: Placed, b: Placed) => Number(!onTeam(a)) - Number(!onTeam(b)) || byOrder(a, b);
const lastFirst = (a: Placed, b: Placed) => b.changed - a.changed;
const EARLIER_ORDER = 'wallfacer-backlog-sort-mode';
const WEEK = 7 * 24 * 3600_000;

export const useBoardStore = defineStore('board', () => {
  const tasks = useTaskStore();
  const team = useTeamStore();
  const projects = useProjectsStore();
  const config = useConfigStore();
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

  const { view: chosen, change } = useDisplay<BoardView>('board', STANDARD, VALUES);
  const onPhone = useMedia(ONE_COLUMN);
  // What a person wants of the board on a phone is known, so nothing of it is a choice there.
  const shownAs = computed(() => (onPhone.value ? STANDARD : chosen.value));
  /** A line has no room for more. */
  const large = computed(() => shownAs.value.cards === 'large' && shownAs.value.layout !== 'list');
  // The order of the backlog was a choice of its own before there were others.
  if (getStored(EARLIER_ORDER) === 'impact') change({ order: 'impact' });
  removeStored(EARLIER_ORDER);

  // The order of a backlog that a team shares, from when the person has changed it until the server tells it.
  const dropped = ref<string[]>();
  watch(view, () => { dropped.value = undefined; });
  function backlogOf(cards: Placed[]): Placed[] {
    const { value: order } = dropped;
    if (order) return cards.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
    return ordered(cards.sort(view.value ? sharedFirst : byOrder), shownAs.value.order);
  }

  /** The cards of every project, in their order. */
  const placed = computed<Record<ColumnId, Placed[]>>(() => {
    const of: Record<ColumnId, Placed[]> = { backlog: [], progress: [], waiting: [], done: [] };
    for (const card of cardsOf(tasks.tasks, view.value)) of[columnOf(card)].push(card);
    const by = (cards: Placed[]) => ordered(cards, shownAs.value.order);
    return { backlog: backlogOf(of.backlog), progress: by(of.progress.sort(byPlace)), waiting: by(of.waiting.sort(byPlace)), done: by(of.done.sort(lastFirst)) };
  });
  // A project that somebody else has closed can have a task that nobody has finished.
  const inView = (card: Placed) => {
    const { project } = card.task ?? card.team;
    return projects.shows(project) || (projects.view === ALL && columnOf(card) !== 'done');
  };
  const isWanted = (card: Placed) => {
    const { finished } = shownAs.value;
    return finished === 'all' || columnOf(card) !== 'done' || (finished === 'week' && Date.now() - card.changed < WEEK);
  };
  const columns = computed<Record<ColumnId, Column<Placed>>>(() => {
    const passes = (card: Placed) => found(card, asked.value, view.value) && isOf(card.team ?? { owner: view.value?.you ?? '' }, whose.value);
    const column = (id: ColumnId): Column<Placed> => {
      const all = placed.value[id].filter((card) => inView(card) && isWanted(card));
      return { all, shown: all.filter(passes) };
    };
    return { backlog: column('backlog'), progress: column('progress'), waiting: column('waiting'), done: column('done') };
  });

  /** How many finished tasks the choice of the person leaves out. */
  const hidden = computed(() => placed.value.done.filter((card) => inView(card) && !isWanted(card)).length);

  /** All that the board can show, whatever the filter leaves. */
  const cards = computed(() => Object.values(columns.value).flatMap((c) => c.all));

  /** Whether the head over a card says something of it. */
  const inHead = (what: GroupBy) => what === (shownAs.value.layout === 'lanes' ? shownAs.value.lanes : shownAs.value.group);
  // Every card asks for it, so it is worked out once.
  const several = steady(() => ({
    model: differ(cards.value.flatMap((c) => c.task ?? []), (t) => modelOfTask(config.server, t)),
    project: differ(cards.value, (c) => (c.task ?? c.team).project ?? ''),
    tags: cards.value.length > 1 ? cards.value[0].tags.filter((tag) => cards.value.every((c) => c.tags.includes(tag))) : [],
  }));
  /** Whether a card says something: it tells the cards of the board apart, and its head does not say it already. */
  const tells = (what: 'model' | 'project' | 'person') => (what === 'person' ? !!view.value : several.value[what]) && !inHead(what);
  const tellsTag = (tag: string, of: readonly string[]) => !several.value.tags.includes(tag) && !(inHead('tag') && tag === labelTag(of));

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
    const backlog = new Map(placed.value.backlog.map((c) => [c.id, c]));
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
    return moving.run(card.id, () => tasks.send(card.id, call('POST /tasks/{id}/move', { id: card.id, body: { after } })));
  }

  const first = steady(() => {
    const { backlog } = placed.value;
    return [backlog.find(alone), backlog.find((c) => !alone(c))].map((c) => c?.id);
  });
  /** Whether a card of the backlog can come before others, which another order does not let the person decide. */
  const canMoveUp = (id: string) => shownAs.value.order === 'hand' && !first.value.includes(id);

  /** Moves a card of the backlog by so many places among those that are shown, up when it is negative. */
  function move(id: string, by: number, among = columns.value.backlog.shown): Promise<boolean> {
    const card = placed.value.backlog.find((c) => c.id === id);
    if (!card || shownAs.value.order !== 'hand' || moving.busy(id)) return Promise.resolve(false);
    const all = among.filter((c) => alone(c) === alone(card));
    const others = all.filter((c) => c !== card);
    const to = Math.max(0, Math.min(others.length, all.indexOf(card) + by));
    return all[to] === card ? Promise.resolve(false) : drop(card, others.toSpliced(to, 0, card));
  }
  /** Puts a card before all others, also those that the page hides: the automation knows no filter. */
  const moveToTop = (id: string) => move(id, -Infinity, placed.value.backlog);

  /** Filters by one tag, as the filter field takes it. */
  function filterByTag(tag: string) {
    filter.value = tagFilter(tag);
  }

  return { filter, asked, people, whose, filtered, showAll, onPhone, view: shownAs, large, tells, tellsTag, change, columns, hidden, cards, drop, canMoveUp, move, moveToTop, filterByTag };
});
