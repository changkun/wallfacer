// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches.
import { computed } from 'vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog when there is room.' },
  { id: 'autotest', label: 'Test', help: 'Let an agent test each result.' },
  { id: 'review', label: 'Review', help: 'Let agents argue about each result, instead of the test.' },
  { id: 'autosubmit', label: 'Submit', help: 'Accept finished tasks, so that their work lands. With Test or Review on, only those that passed.' },
  { id: 'autosync', label: 'Catch up', help: 'Rebase waiting tasks on the base branch.' },
  { id: 'repair', label: 'Repair', help: 'Send the agent the checks that fail on GitHub.' },
  { id: 'revise', label: 'Revise', help: 'Send the agent the reviews on GitHub. Those of people who may not write to the repository wait for you.' },
] as const;
export type Automation = typeof AUTOMATION[number]['id'];

/** Which of them are on in the open workspace. */
export function useAutomation() {
  const workspace = useOpenWorkspaceStore();
  return computed<Record<Automation, boolean>>(() => {
    const { autoimplement = false, autotest = false, review = false, autosubmit = false, autosync = false, repair = false, revise = false } = workspace.state?.automation ?? {};
    return { autoimplement, autotest, review, autosubmit, autosync, repair, revise };
  });
}
