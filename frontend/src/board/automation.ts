// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches. watcher is what the server calls the part that does it, in the health it tells.
import { computed } from 'vue';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog', watcher: 'auto-promote' },
  { id: 'autotest', label: 'Test', help: 'Test every result with an agent', watcher: 'auto-test' },
  { id: 'review', label: 'Review', help: 'Review every result with several agents instead of a test', watcher: 'auto-review' },
  { id: 'autosubmit', label: 'Accept', help: 'Accept results that passed the test or review', watcher: 'auto-submit' },
  { id: 'autosync', label: 'Sync', help: 'Rebase waiting tasks on the base branch', watcher: 'auto-sync' },
  { id: 'repair', label: 'Fix checks', help: 'Send failed GitHub checks to the agent', watcher: 'host' },
  { id: 'revise', label: 'Address reviews', help: 'Send GitHub reviews by people with write access to the agent', watcher: 'host' },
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
