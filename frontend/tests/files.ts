// A person who gives files to a field, and the server that keeps them.
import type { AttachedFile } from '../src/api/types';
import { settle, WithHeaders } from './page';

/** One that the server has. */
export const aKept = (id: string, name: string, type = 'text/plain'): AttachedFile => ({ id, name, size: 1, type });

export const aFile = (name: string, content = 'x', type = 'text/plain') => new File([content], name, { type });

/** Answers a request that keeps a file, under the IDs f1, f2 and so on. */
export function keeper() {
  let n = 0;
  return (file: File, url: URL): AttachedFile => (
    { id: `f${++n}`, name: url.searchParams.get('name')!, size: file.size, type: file.type || 'application/octet-stream' });
}
/** Answers that keep the files of an agent, for serve(). */
export const keeping = () => ({ 'POST /attachments': keeper() });

/** What the server answers when it is asked for a file: its text as it is, and not as JSON. */
export const theText = (text: string) => new Response(text, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });

/** What it answers for a file that is not text: how large it is. */
export const notText = (size = 7) => new WithHeaders({ binary: true, size }, { 'X-File-Binary': 'true', 'X-File-Size': `${size}` });

interface Given {
  files?: File[];
  text?: string;
  /** The names of those that are folders. */
  folders?: string[];
}
const carried = ({ files = [], text = '', folders = [] }: Given) => ({
  files, types: [...(text ? ['text/plain'] : []), ...(files.length ? ['Files'] : [])], dropEffect: 'copy',
  items: files.map((f) => ({ webkitGetAsEntry: () => ({ name: f.name, isDirectory: folders.includes(f.name) }) })),
  getData: (type: string) => (type === 'text/plain' ? text : ''),
});

/** Sends the event and answers whether the browser would still do what it does by itself. */
async function send(on: EventTarget, type: string, given: Given, as: 'dataTransfer' | 'clipboardData'): Promise<boolean> {
  const event = new Event(type, { bubbles: true, cancelable: true });
  Object.defineProperty(event, as, { value: carried(given) });
  const goesOn = on.dispatchEvent(event);
  await settle();
  return goesOn;
}
export const drop = (on: EventTarget, given: Given) => send(on, 'drop', given, 'dataTransfer');
export const paste = (on: EventTarget, given: Given) => send(on, 'paste', given, 'clipboardData');

/** The files that are listed under a name, without their sizes. */
export const listed = (label: string) => [...document.querySelectorAll(`[aria-label="${label}"] li`)].map((li) => li.querySelector('a, span')!.querySelector('span')!.textContent);
