// What the layouts of the board share, made once by the board and handed down.
import type { BranchFacts } from './branchFacts';
import type { useDropping } from './dropping';
import type { useGrouping } from './grouping';

export interface Parts {
  grouping: ReturnType<typeof useGrouping>;
  dropping: ReturnType<typeof useDropping>;
  factsOf: (id: string) => BranchFacts;
  /** The person has put a card in its place, so it does not glide there. */
  placed: () => void;
}
