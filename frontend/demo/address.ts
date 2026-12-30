// How the recording names what was asked. The recorder writes the names and the demo looks
// them up, so this file imports nothing.

/** The address in front of everything that is about the open workspace. */
const WORKSPACE = /^\/api\/o\/local\/w\/[^/]+(?=\/|$)/;

/** The address of a request as the contract of the API names it: without the workspace. */
export const plainPath = (path: string) => path.replace(WORKSPACE, '') || '/';

/** The name of an answer: its address, and what was asked, in an order that does not depend on who asked. */
export function nameOf(path: string, query: URLSearchParams): string {
  const asked = [...query].filter(([name]) => name !== 'token').map(([name, value]) => `${name}=${value}`).sort();
  return decodeURIComponent(plainPath(path)) + (asked.length ? `?${asked.join('&')}` : '');
}

/** The file of the recording that has an answer. Each is loaded when something in it is asked for. */
export function partOf(name: string): string {
  const [, first = '', second = ''] = name.split(/[/?]/);
  if (first === 'api') return ['agents', 'flows', 'system-prompts'].includes(second) ? 'agents' : 'computer';
  if (first === 'explorer' || first === 'files') return 'files';
  if (first === 'tasks') return second ? 'tasks' : 'workspace';
  return ['agent', 'notes', 'specs', 'shipping'].includes(first) ? first : 'workspace';
}

/** The name of a file that holds a picture of the recording. */
export const pictureFile = (name: string) => name.slice(1).replace(/[^\w.-]+/g, '-');
