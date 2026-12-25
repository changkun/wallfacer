// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches; only the one that pushes holds for all of them.
import { computed } from 'vue';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog when there is room.' },
  { id: 'autotest', label: 'Test', help: 'Let an agent test each result.' },
  { id: 'review', label: 'Review', help: 'Let agents argue about each result, instead of the test.' },
  { id: 'autosubmit', label: 'Submit', help: 'Commit and close finished tasks. With Test or Review on, only those that passed.' },
  { id: 'autosync', label: 'Catch up', help: 'Rebase waiting tasks on the base branch.' },
  { id: 'repair', label: 'Repair', help: 'Send the agent the checks that fail on GitHub.' },
  { id: 'revise', label: 'Revise', help: 'Send the agent the reviews on GitHub. Those of people who may not write to the repository wait for you.' },
  { id: 'autopush', label: 'Push', help: 'Push the commits of finished tasks.' },
] as const;
export type Automation = typeof AUTOMATION[number]['id'];

/** Which of them are on in the open workspace. */
export function useAutomation() {
  const config = useConfigStore();
  const workspace = useOpenWorkspaceStore();
  return computed<Record<Automation, boolean>>(() => {
    const { autoimplement = false, autotest = false, review = false, autosubmit = false, autosync = false, repair = false, revise = false } = workspace.state?.automation ?? {};
    return { autoimplement, autotest, review, autosubmit, autosync, repair, revise, autopush: config.server?.autopush ?? false };
  });
}
