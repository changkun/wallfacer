// How a page shows what it has: in which layout, which groups and which order, and what of
// each thing. A page adds what else there is to choose on it.

export interface View {
  layout: string;
  group: string;
  order: string;
  /** What is shown of each thing. */
  shown: string[];
}

export interface Choice<V extends string = string> {
  value: V;
  label: string;
  hint?: string;
}

/** A layout, as the menu offers it. */
export interface Layout<V extends string = string> extends Choice<V> {
  icon: 'board' | 'graph' | 'list';
}

/** A line of the menu Display: one of several, or yes or no where there are no options. */
export interface Line {
  key: string;
  label: string;
  options?: readonly Choice[];
}

/** The lines for the choices of a view, which know what each can be. */
export type LineOf<V> = { [K in keyof V & string]: V[K] extends boolean ? { key: K; label: string } : V[K] extends string ? { key: K; label: string; options: readonly Choice<V[K]>[] } : never }[keyof V & string];

/** The list with one more of its values, or without one that it has, in the order of all. */
export const toggled = <P extends string>(shown: readonly P[], one: P, all: readonly P[]): P[] => all.filter((p) => (p === one ? !shown.includes(p) : shown.includes(p)));
