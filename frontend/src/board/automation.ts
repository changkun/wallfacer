// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches. watcher is what the server calls the part that does it, in the health it tells.
import { computed } from 'vue';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog', watcher: 'auto-promote' },
  { id: 'autotest', label: 'Test', help: 'An agent tests each result', watcher: 'auto-test' },
  { id: 'review', label: 'Review', help: 'Agents argue about each result, instead of the test', watcher: 'auto-review' },
  { id: 'autosubmit', label: 'Submit', help: 'Accept what is finished, and has passed Test or Review', watcher: 'auto-submit' },
  { id: 'autosync', label: 'Catch up', help: 'Rebase waiting tasks on the base branch', watcher: 'auto-sync' },
  { id: 'repair', label: 'Repair', help: 'Send failed checks of GitHub to the agent', watcher: 'host' },
  { id: 'revise', label: 'Revise', help: 'Send reviews on GitHub to the agent, from people who may write to the repository', watcher: 'host' },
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

/** Those of them that rest after an error, each with its cause. They go on by themselves. */
export function useStopped() {
  const workspace = useOpenWorkspaceStore();
  const automation = useAutomation();
  return computed(() => new Map(AUTOMATION.flatMap(({ id, watcher }): [Automation, string][] => {
    const health = workspace.state?.watcher_health?.find((w) => w.name === watcher);
    return automation.value[id] && health?.healthy === false ? [[id, health.last_reason ?? '']] : [];
  })));
}
