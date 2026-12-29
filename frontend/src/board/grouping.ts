// The groups in which the board shows its tasks: its columns, the sections of its list and its
// lanes. A task is in one group. Grouping changes no task.
import { computed } from 'vue';
import { useMedia } from '../lib/useSize';
import { logoOf, modelName, modelOfTask } from '../models/models';
import { useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { personOf, titleOf } from '../team/board';
import { useTeamStore } from '../team/team';
import { groupsOf as inGroups, type Column, type Group as GroupOf, type Head } from '../ui/groups';
import { useBoardStore } from './board';
import { COLUMNS, statusHead, type ColumnId } from './columns';
import { ONE_COLUMN } from './folding';
import { ordered } from './order';
import { columnOf, type Placed } from './placed';
import { orderTags } from './tagBadge';
import type { BoardView, GroupBy } from './view';

export type Group = GroupOf<Placed>;

const STATUSES = Object.keys(COLUMNS) as ColumnId[];
const EVERYTHING: Head = { id: 'all', name: 'Tasks' };
/** What wants the person first, where tasks of every state stand together. */
const TOGETHER: ColumnId[] = ['waiting', 'progress', 'backlog', 'done'];
/** What a task has beside its state. */
const KINDS = ['project', 'person', 'tag', 'model'] as const satisfies GroupBy[];

/** The tag that a task is grouped by: its first that is a label and no priority or impact. */
export const labelTag = (tags: readonly string[]) => orderTags(tags).find((t) => t.kind === 'label')?.rawTag ?? '';

export function useGrouping() {
  const board = useBoardStore();
  const projects = useProjectsStore();
  const team = useTeamStore();
  const config = useConfigStore();
  const onPhone = useMedia(ONE_COLUMN);
  const people = computed(() => team.board?.view);

  const personHead = (id: string): Head => {
    const view = people.value;
    const person = view && personOf(view, id);
    return person ? { id, name: id === view.you ? 'You' : titleOf(view, id), person } : { id, name: id ? 'Someone' : 'Nobody' };
  };
  function modelHead({ task }: Placed): Head {
    if (!task) return { id: '', name: 'No model' };
    const model = modelOfTask(config.server, task);
    const name = modelName(config.server, model) || 'Default';
    return { id: name, name, logo: logoOf(config.server, model) };
  }
  function headOf(by: GroupBy, card: Placed): Head {
    const work = card.task ?? card.team;
    switch (by) {
      case 'status': return statusHead(columnOf(card));
      case 'project': return projects.headOf(work.project ?? '');
      case 'person': return personHead(card.team ? card.team.owner : people.value?.you ?? '');
      case 'tag': { const tag = labelTag(card.tags); return tag ? { id: tag, name: tag, tile: tag } : { id: '', name: 'No tag' }; }
      case 'model': return modelHead(card);
      case 'none': return EVERYTHING;
    }
  }

  /** Those of which this workspace has something, which a choice of before can still be. */
  const possible = computed(() => {
    const there = { project: projects.together, person: !!people.value, tag: board.cards.some((c) => labelTag(c.tags)), model: board.cards.some((c) => c.task) };
    return KINDS.filter((by) => there[by]);
  });
  /** Those that divide the tasks of this moment. */
  const dividing = computed(() => possible.value.filter((by) => new Set(board.cards.map((c) => headOf(by, c).id)).size > 1));

  /** What the lanes are, or would be, and none where nothing divides the tasks. */
  const lanesBy = computed<GroupBy>(() => {
    const { layout: now, lanes: chosen } = board.view;
    return (now === 'lanes' ? possible : dividing).value.find((by) => by === chosen) ?? dividing.value[0] ?? 'none';
  });
  /** The board has one layout on a phone, and no lanes where these would be one. */
  const layout = computed<BoardView['layout']>(() => (onPhone.value || (board.view.layout === 'lanes' && lanesBy.value === 'none') ? 'columns' : board.view.layout));
  /** By what a layout has its columns or its sections. A single column would be a list. */
  function groupIn(of: BoardView['layout']): GroupBy {
    if (onPhone.value || of === 'lanes') return 'status';
    const { group: chosen } = board.view;
    return chosen === 'none' && of === 'list' ? 'none' : possible.value.find((by) => by === chosen) ?? 'status';
  }
  const group = computed(() => groupIn(layout.value));

  /** What can be chosen in the layout that is shown. The choice of before stays among them. */
  const choices = computed<GroupBy[]>(() => {
    const kinds = (now: GroupBy) => possible.value.filter((by) => by === now || dividing.value.includes(by));
    if (layout.value === 'lanes') return kinds(lanesBy.value);
    return ['status', ...kinds(group.value), ...(layout.value === 'list' ? ['none' as const] : [])];
  });

  /** Those that are there also with nothing in them. */
  function always(by: GroupBy): Head[] {
    if (by === 'status') return STATUSES.map(statusHead);
    if (by === 'project') return projects.open.map((p) => projects.headOf(p.id));
    return by === 'person' && people.value ? [personHead(people.value.you)] : [];
  }

  /** The groups of some cards, by the same heads whatever the filter leaves of them. */
  const groupsOf = (by: GroupBy, cards: Column<Placed>): Group[] => inGroups(cards, (card) => headOf(by, card), always(by));

  /** All cards in one order. */
  const together = computed<Column<Placed>>(() => {
    const all = (of: 'all' | 'shown') => ordered(TOGETHER.flatMap((id) => board.columns[id][of]), board.view.order);
    return { all: all('all'), shown: all('shown') };
  });
  const groups = computed(() => groupsOf(group.value, together.value));
  const lanes = computed(() => (lanesBy.value === 'none' ? [] : groupsOf(lanesBy.value, together.value).filter((lane) => lane.all.length)));

  return { layout, group, lanesBy, choices, together, groups, lanes, groupIn, groupsOf, headOf };
}
