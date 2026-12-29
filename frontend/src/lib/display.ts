// How a page shows what it has: as columns or as a list, in which groups and which order,
// and what of each thing.

export type Layout = 'board' | 'list';
export type Finished = 'all' | 'week' | 'none';

export interface View<Group extends string = string, Order extends string = string, Property extends string = string> {
  layout: Layout;
  /** What the columns are, and the groups of a list. */
  group: Group;
  /** What divides the columns of a board once more, across. */
  rows: Group;
  order: Order;
  finished: Finished;
  /** Whether a column with nothing in it has its whole width. */
  empty: boolean;
  /** What is shown of each thing. */
  shown: Property[];
}

/** The list with one more of its values, or without one that it has, in the order of all. */
export const toggled = <P extends string>(shown: readonly P[], one: P, all: readonly P[]): P[] => all.filter((p) => (p === one ? !shown.includes(p) : shown.includes(p)));
