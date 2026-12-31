// The films of the start page, by their names. The texts to them are those of the page, site/src/text.ts.
import { ship } from './ship';
import * as short from './short';
import type { Stage } from './stage';

export interface Film {
  /** Where the console is when it begins. */
  at: string;
  /** How long each of its parts takes, in seconds. The page draws how far it is. */
  parts: number[];
  play: (stage: Stage) => Promise<void>;
}

export const FILMS: Record<string, Film> = { ship, ...short };
export const filmOf = (name: string | null): Film | undefined => (name && Object.hasOwn(FILMS, name) ? FILMS[name] : undefined);
