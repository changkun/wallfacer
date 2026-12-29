// How a page shows what it has: in which arrangement, which groups and which order. A page adds
// what else there is to choose on it.
import type { Glyph } from './labels';

export interface View {
  layout: string;
  group: string;
  order: string;
}

/** Every value that each choice of a view can have. */
export type Values<V> = { [K in keyof V]: readonly V[K][] };

export interface Choice<V extends string = string> {
  value: V;
  label: string;
  hint?: string;
}

/** Choices from a table of their names, in its order. */
export const choicesIn = <V extends string>(names: Record<V, string>): Choice<V>[] => (Object.entries(names) as [V, string][]).map(([value, label]) => ({ value, label }));
export const valuesIn = <V extends string>(names: Record<V, string>) => Object.keys(names) as V[];

/** What a page looks like in an arrangement: its things as their states, where they would be. */
export type Picture =
  | { as: 'columns' | 'list'; groups: Glyph[][] }
  /** Of each lane, its columns. */
  | { as: 'lanes'; lanes: Glyph[][][] }
  /** The places are in any unit, and a line joins two of the things by their indexes. */
  | { as: 'map'; things: { x: number; y: number; state: Glyph }[]; lines: [number, number][] };

/** A layout, as the menu View offers it. */
export interface Arrangement<V extends string = string> extends Choice<V> {
  picture: Picture;
}

/** A row of that menu: one of several, which stand side by side when they are few. */
export interface Row<K extends string = string> {
  key: K;
  label: string;
  options: readonly Choice[];
  few?: boolean;
}
