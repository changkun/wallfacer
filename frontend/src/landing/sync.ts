// Bringing a branch and that of its remote together. The server does it with git alone, or makes a
// task whose agent resolves the conflicts.
import { withNames } from '../api/client';
import type { BranchSynced } from '../api/types.gen';
import { useAction, type Action, type ActionOptions } from '../ui/action';

/** An action that syncs a branch. A failure names the files that are in the way. */
export function useSync<Args extends unknown[]>(work: (...args: Args) => Promise<BranchSynced>, options: Pick<ActionOptions<Args, BranchSynced>, 'failed' | 'key'>): Action<Args> {
  return useAction(async (...args: Args) => {
    try {
      return await work(...args);
    } catch (e) {
      throw withNames(e, 'files');
    }
  }, options);
}
