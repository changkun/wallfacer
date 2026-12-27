// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches.
import { computed } from 'vue';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog' },
  { id: 'autotest', label: 'Test', help: 'An agent tests each result' },
  { id: 'review', label: 'Review', help: 'Agents argue about each result, instead of the test' },
  { id: 'autosubmit', label: 'Submit', help: 'Accept what is finished, and has passed Test or Review' },
  { id: 'autosync', label: 'Catch up', help: 'Rebase waiting tasks on the base branch' },
  { id: 'repair', label: 'Repair', help: 'Send failed checks of GitHub to the agent' },
  { id: 'revise', label: 'Revise', help: 'Send reviews on GitHub to the agent, from people who may write to the repository' },
] as const;
export type Automation = typeof AUTOMATION[number]['id'];

/** Which of them are on in the open workspace, and not held back by a rule. */
export function useAutomation() {
  const workspace = useOpenWorkspaceStore();
  const rules = useRulesStore();
  return computed<Record<Automation, boolean>>(() => {
    const on = (id: Automation) => !!workspace.state?.automation[id] && !rules.against(id);
    return Object.fromEntries(AUTOMATION.map(({ id }) => [id, on(id)])) as Record<Automation, boolean>;
  });
}
