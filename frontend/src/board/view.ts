// What a person can choose about how the board shows its tasks, see lib/display.
import { valuesIn, type Values, type View } from '../lib/display';

export type GroupBy = 'status' | 'project' | 'person' | 'tag' | 'model' | 'none';
export type OrderBy = 'hand' | 'newest' | 'changed' | 'cost' | 'impact';
export type Finished = 'all' | 'week' | 'none';
/** What a card can say beside its title. */
export type Property = 'model' | 'project' | 'tags' | 'person' | 'size' | 'time' | 'cost' | 'spec' | 'text' | 'notes';

export interface BoardView extends View {
  layout: 'columns' | 'list' | 'lanes';
  /** What the columns are, and the groups of a list. */
  group: GroupBy;
  /** What the lanes are, whose columns are the states. */
  lanes: GroupBy;
  order: OrderBy;
  cards: 'small' | 'large';
  finished: Finished;
}

export const STANDARD: BoardView = { layout: 'columns', group: 'status', lanes: 'project', order: 'hand', cards: 'small', finished: 'all' };

export const LAYOUTS: Record<BoardView['layout'], string> = { columns: 'Columns', list: 'List', lanes: 'Lanes' };
export const GROUPS: Record<GroupBy, string> = { status: 'Status', project: 'Project', person: 'Person', tag: 'Tag', model: 'Model', none: 'None' };
export const ORDERS: Record<OrderBy, string> = { hand: 'Manual', newest: 'Created', changed: 'Updated', cost: 'Cost', impact: 'Impact' };
export const CARDS: Record<BoardView['cards'], string> = { small: 'Small', large: 'Large' };
export const FINISHED: Record<Finished, string> = { all: 'All', week: 'Week', none: 'None' };

export const VALUES: Values<BoardView> = {
  layout: valuesIn(LAYOUTS), group: valuesIn(GROUPS), lanes: valuesIn(GROUPS), order: valuesIn(ORDERS), cards: valuesIn(CARDS), finished: valuesIn(FINISHED),
};

const SMALL: Property[] = ['model', 'project', 'tags', 'person', 'size', 'time'];
export const SAYS: Record<BoardView['cards'], Property[]> = { small: SMALL, large: [...SMALL, 'cost', 'spec', 'text', 'notes'] };
