// The drawings of the open workspace, as the server has them.
import { request } from '../api/client';
import type { Drawing } from '../api/types.gen';
import { t } from '../i18n';
import { call } from '../stores/call';
import { inWorkspace } from '../stores/openWorkspace';

export type { Drawing };

/** The address of the file of a drawing of the workspace that is open now. */
export const addressOf = (id: string) => inWorkspace(`/whiteboards/${encodeURIComponent(id)}`);

export const listDrawings = async (signal: AbortSignal) => (await call('GET /whiteboards', { signal })).drawings;
/** Makes an empty one. Without a name it gets a number. */
export const createDrawing = (name = '') => call('POST /whiteboards', { body: { name } });
export const renameDrawing = (id: string, name: string) => call('PATCH /whiteboards/{id}', { id, body: { name } });
export const deleteDrawing = (id: string) => call('DELETE /whiteboards/{id}', { id });

/** Makes a drawing of a file that Excalidraw has written. */
export async function openFile(file: File): Promise<Drawing> {
  const text = await file.text();
  if (!isDrawing(text)) throw new Error(t('“{0}” is not an Excalidraw file.', file.name));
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
