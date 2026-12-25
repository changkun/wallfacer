// The parts of the work that Wallfacer can do by itself; the server keeps
// which of them are on in its configuration.
import type { ServerConfig } from '../api/types';

export const AUTOMATION = [
  { id: 'autoimplement', label: 'Implement', help: 'Start tasks from the backlog when there is room.' },
  { id: 'autotest', label: 'Test', help: 'Let an agent test each result.' },
  { id: 'review', label: 'Review', help: 'Let agents argue about each result, instead of the test.' },
  { id: 'autosubmit', label: 'Submit', help: 'Commit and close finished tasks. With Test or Review on, only those that passed.' },
  { id: 'autosync', label: 'Catch up', help: 'Rebase waiting tasks on the base branch.' },
  { id: 'autopush', label: 'Push', help: 'Push the commits of finished tasks.' },
] as const;
export type Automation = typeof AUTOMATION[number]['id'];

export function anyAutomation(config: ServerConfig | null | undefined): boolean {
  return AUTOMATION.some((a) => config?.[a.id]);
}
