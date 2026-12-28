// The drawings of the open workspace, as the server has them.
import { api, request } from '../api/client';
import type { Full } from '../api/types';
import type { Drawing as DrawingAnswer, DrawingList } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';

export type Drawing = Full<DrawingAnswer>;

/** The address of a drawing of the workspace that is open now. */
export const addressOf = (id: string) => inWorkspace(`/whiteboards/${encodeURIComponent(id)}`);

export async function listDrawings(signal: AbortSignal): Promise<Drawing[]> {
  return (await api<Full<DrawingList>>('GET', inWorkspace('/whiteboards'), undefined, signal)).drawings;
}
/** Makes an empty one. Without a name it gets a number. */
export const createDrawing = (name = '') => api<Drawing>('POST', inWorkspace('/whiteboards'), { name });
export const renameDrawing = (id: string, name: string) => api<Drawing>('PATCH', addressOf(id), { name });
export const deleteDrawing = (id: string) => api('DELETE', addressOf(id));

/** Makes a drawing of a file that Excalidraw has written. */
export async function openFile(file: File): Promise<Drawing> {
  const text = await file.text();
  if (!isDrawing(text)) throw new Error(`“${file.name}” is not a file of Excalidraw.`);
  const made = await createDrawing(file.name.replace(/(\.excalidraw)?(\.json)?$/, '').slice(0, 100));
  await request('PUT', addressOf(made.id), { headers: { 'Content-Type': 'application/json' }, body: text });
  return made;
}

function isDrawing(text: string): boolean {
  try {
    const { type, elements } = JSON.parse(text) as { type?: string; elements?: unknown };
    return type === 'excalidraw' && Array.isArray(elements);
  } catch {
    return false;
  }
}
