// What a person can choose about how the board shows its tasks, see lib/display.
import { t } from '../i18n';
import { valuesIn, type Values, type View } from '../lib/display';

export type GroupBy = 'status' | 'project' | 'person' | 'tag' | 'model' | 'none';
export type OrderBy = 'hand' | 'newest' | 'changed';
export type Finished = 'all' | 'week' | 'none';

export interface BoardView extends View {
  layout: 'columns' | 'list' | 'lanes';
  /** What the columns are, and the groups of a list. */
  group: GroupBy;
  /** What the lanes are, whose columns are the states. */
  lanes: GroupBy;
  order: OrderBy;
  /** Large ones have the text, the spec, the cost and all notes too, see facts.ts. */
  cards: 'small' | 'large';
  finished: Finished;
}

export const STANDARD: BoardView = { layout: 'columns', group: 'status', lanes: 'project', order: 'hand', cards: 'small', finished: 'all' };

export const LAYOUTS: Record<BoardView['layout'], string> = { columns: t('Columns'), list: t('List'), lanes: t('Lanes') };
export const GROUPS: Record<GroupBy, string> = { status: t('Status'), project: t('Project'), person: t('Person'), tag: t('Tag'), model: t('Model'), none: t('None') };
export const ORDERS: Record<OrderBy, string> = { hand: t('Manual'), newest: t('Created'), changed: t('Updated') };
export const CARDS: Record<BoardView['cards'], string> = { small: t('Small'), large: t('Large') };
export const FINISHED: Record<Finished, string> = { all: t('All'), week: t('Week', { as: 'last' }), none: t('None', { as: 'shown' }) };

export const VALUES: Values<BoardView> = {
  layout: valuesIn(LAYOUTS), group: valuesIn(GROUPS), lanes: valuesIn(GROUPS), order: valuesIn(ORDERS), cards: valuesIn(CARDS), finished: valuesIn(FINISHED),
};
