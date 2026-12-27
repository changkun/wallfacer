import type { Project } from '../src/api/types';
import { useProjectsStore } from '../src/projects/projects';
import { press, settle } from './page';

export const GENERAL: Project = { id: '', name: 'General', goal: '' };
export const REPORTS: Project = { id: 'p1', name: 'Reports', goal: 'A **PDF** each month' };
export const SEARCH: Project = { id: 'p2', name: 'Search', goal: '' };

/** The server says which projects there are, General and Reports by themselves. */
export async function withProjects(...more: Project[]) {
  useProjectsStore().tell([GENERAL, REPORTS, ...more]);
  await settle();
}

/** The list that a select with this name opens. */
export async function choose(select: string, option: string | RegExp, within?: ParentNode) {
  await press(select, within);
  await press(option, document.querySelector('[role="listbox"]')!);
}
