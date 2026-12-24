// The addresses of the console that other screens link to.
import type { RouteLocationPathRaw } from 'vue-router';

export const BOARD = '/board';

/** The board with a task open, on the tab that is named. */
export function taskLink(id: string, tab?: string): RouteLocationPathRaw {
  return { path: BOARD, query: tab ? { task: id, tab } : { task: id } };
}

/** The plan with a spec open. */
export function specLink(path: string): RouteLocationPathRaw {
  return { path: '/plan', query: { spec: path } };
}
