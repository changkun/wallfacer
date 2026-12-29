// The parts of the work that Wallfacer can do by itself. Each workspace has its
// own switches. watcher is what the server calls the part that does it, in the health it tells.
import { computed } from 'vue';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const AUTOMATION = [
  { id: 'issues', label: 'Create tasks from issues', watcher: 'issues' },
  { id: 'errors', label: 'Create tasks from errors', watcher: 'errors' },
  { id: 'autoimplement', label: 'Start tasks', watcher: 'auto-promote' },
  { id: 'autotest', label: 'Test each result', watcher: 'auto-test' },
  { id: 'review', label: 'Review each result', watcher: 'auto-review' },
  { id: 'autosubmit', label: 'Merge finished work', watcher: 'auto-submit' },
  { id: 'repair', label: 'Fix failed checks', watcher: 'host' },
] as const;
export type Automation = typeof AUTOMATION[number]['id'];

/** Those that can do something in the open workspace, which the server knows. */
export function useRows() {
  const workspace = useOpenWorkspaceStore();
  return computed(() => AUTOMATION.filter(({ id }) => workspace.state?.automation_rows.includes(id)));
}

/** Which of them are on in the open workspace, and not held back by a rule. */
export function useAutomation() {
  const workspace = useOpenWorkspaceStore();
  const rules = useRulesStore();
  const rows = useRows();
  return computed<Record<Automation, boolean>>(() => {
    const on = (id: Automation) => !!workspace.state?.automation[id] && !rules.against(id) && rows.value.some((row) => row.id === id);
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
