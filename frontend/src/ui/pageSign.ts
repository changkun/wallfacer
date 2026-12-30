// What an entry of the navigation says besides its name.

export interface PageSign {
  /** In words, for a tooltip and a screen reader. */
  text: string;
  /** How much waits for the person. Without it there is a dot, or the mark that something runs. */
  count?: number;
  runs?: boolean;
  /** The dot is gold: it waits as well, and has no number. */
  waits?: boolean;
}

/** What a person reads of an entry with a sign beside its name. */
export const spoken = (name: string, sign?: Pick<PageSign, 'text'>) => (sign ? `${name}, ${sign.text}` : undefined);
