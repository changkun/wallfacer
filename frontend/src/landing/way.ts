// What becomes of the work of a task when a person accepts it: what its workspace has chosen, or
// what a rule of the organization asks for in its place. The server decides it once more when
// the work lands; this is for the names of the buttons.
import type { Task } from '../api/types';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { pullState } from './pulls';

/** Merged into its branch, put into a pull request, or added to the one that is open. */
export type Way = 'merge' | 'pull' | 'update';

export function useWay() {
  const open = useOpenWorkspaceStore();
  const rules = useRulesStore();

  return (task: Pick<Task, 'worktree_paths' | 'pulls' | 'landing'>): Way => {
    const pullIn = (folder: string) => {
      const pull = task.pulls?.[folder];
      return pull && pullState(pull) === 'open' ? pull : undefined;
    };
    const byPull = (folder: string) => {
      if (pullIn(folder)?.wanted || task.landing?.in_pull?.includes(folder)) return true;
      if (open.state?.local.includes(folder)) return false;
      const shipping = open.state?.workspace;
      const land = rules.here?.lands[folder] ?? (shipping?.shipping_of[folder] ?? shipping?.shipping)?.land;
      return land === 'pull' || land === 'pull_auto';
    };
    const own = Object.keys(task.worktree_paths ?? {});
    const folders = own.length ? own : open.folders;
    if (!folders.length || !folders.every(byPull)) return 'merge';
    return folders.every(pullIn) ? 'update' : 'pull';
  };
}
