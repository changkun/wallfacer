// The groups in which the board shows its tasks: the columns of one layout and the sections of
// the other. A task is in one group. Grouping changes no task.
import { computed } from 'vue';
import { logoOf, modelName, modelOfTask } from '../models/models';
import { ALL, useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { personOf, titleOf } from '../team/board';
import { useTeamStore } from '../team/team';
import { useBoardStore } from './board';
import { COLUMNS, statusHead, type Column, type ColumnId, type Head } from './columns';
import { ordered } from './order';
import { columnOf, type Placed } from './placed';
import { orderTags } from './tagBadge';
import type { GroupBy } from './view';

export interface Group extends Head, Column<Placed> {}

const STATUSES = Object.keys(COLUMNS) as ColumnId[];
/** What wants the person first, where tasks of every state stand together. */
const TOGETHER: ColumnId[] = ['waiting', 'progress', 'backlog', 'done'];

/** The tag that a task is grouped by: its first that is a label and no priority or impact. */
export const labelTag = (tags: readonly string[]) => orderTags(tags).find((t) => t.kind === 'label')?.rawTag ?? '';

export function useGrouping() {
  const board = useBoardStore();
  const projects = useProjectsStore();
  const team = useTeamStore();
  const config = useConfigStore();
  const people = computed(() => team.board?.view);

  /** Those by which this workspace can be grouped now. */
  const choices = computed(() => ([
    ['status', 'Status', true],
    ['project', 'Project', projects.several && projects.view === ALL],
    ['person', 'Person', !!people.value],
    ['tag', 'Tag', board.cards.some((c) => labelTag(c.tags))],
    ['model', 'Model', board.cards.some((c) => c.task)],
    ['none', 'None', true],
  ] as const satisfies [GroupBy, string, boolean][]).filter(([, , there]) => there).map(([value, label]) => ({ value, label })));
  /** The choice, unless there is nothing of that kind here. */
  const possible = (by: GroupBy, otherwise: GroupBy) => (choices.value.some((c) => c.value === by) ? by : otherwise);
  const group = computed(() => possible(board.view.group, 'status'));
  const rows = computed(() => (possible(board.view.rows, 'none') === group.value ? 'none' : possible(board.view.rows, 'none')));

  const personHead = (id: string): Head => {
    const view = people.value;
    const person = view && personOf(view, id);
    return person ? { id, name: id === view.you ? 'You' : titleOf(view, id), person } : { id, name: id ? 'Somebody' : 'Nobody' };
  };
  const projectHead = (id: string): Head => { const name = projects.find(id)?.name ?? 'Project'; return { id, name, tile: name }; };
  function modelHead({ task }: Placed): Head {
    if (!task || task.kind === 'routine') return { id: '', name: 'No model' };
    const model = modelOfTask(config.server, task);
    const name = modelName(config.server, model) || 'Default';
    return { id: name, name, logo: logoOf(config.server, model) };
  }
  function headOf(by: GroupBy, card: Placed): Head {
    const work = card.task ?? card.team;
    switch (by) {
      case 'status': return statusHead(columnOf(card));
      case 'project': return projectHead(work.project ?? '');
      case 'person': return personHead(card.team ? card.team.owner : people.value?.you ?? '');
      case 'tag': { const tag = labelTag(card.tags); return tag ? { id: tag, name: tag, tile: tag } : { id: '', name: 'No tag' }; }
      case 'model': return modelHead(card);
      case 'none': return { id: 'all', name: 'All tasks' };
    }
  }
  /** Those that are there also with nothing in them. */
  function always(by: GroupBy): Head[] {
    if (by === 'status') return STATUSES.filter((id) => id !== 'done' || board.view.finished !== 'none').map(statusHead);
    if (by === 'project') return projects.open.map((p) => projectHead(p.id));
    return by === 'person' && people.value ? [personHead(people.value.you)] : [];
  }

  /** The groups of some cards, by the same heads whatever the filter leaves of them. */
  function groupsOf(by: GroupBy, cards: Column<Placed>): Group[] {
    const groups = new Map(always(by).map((h) => [h.id, { ...h, all: [], shown: [] } as Group]));
    const known = groups.size;
    const into = (card: Placed) => {
      const head = headOf(by, card);
      if (!groups.has(head.id)) groups.set(head.id, { ...head, all: [], shown: [] });
      return groups.get(head.id)!;
    };
    for (const card of cards.all) into(card).all.push(card);
    for (const card of cards.shown) into(card).shown.push(card);
    const [fixed, found] = [[...groups.values()].slice(0, known), [...groups.values()].slice(known)];
    // Those without a value come last.
    return [...fixed, ...found.sort((a, b) => Number(!a.id) - Number(!b.id) || a.name.localeCompare(b.name))];
  }

  /** All cards in one order. */
  const together = computed<Column<Placed>>(() => {
    const all = (of: 'all' | 'shown') => ordered(TOGETHER.flatMap((id) => board.columns[id][of]), board.view.order);
    return { all: all('all'), shown: all('shown') };
  });
  const groups = computed(() => groupsOf(group.value, together.value));
  const lanes = computed(() => (rows.value === 'none' ? [] : groupsOf(rows.value, together.value).filter((lane) => lane.all.length)));

  return { choices, group, rows, groups, lanes, groupsOf, headOf };
}
