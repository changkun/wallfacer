// What an agent gets of a drawing, and what it can be asked to make of it. The drawing goes
// with the message as a picture and in words.
import { keepFile } from '../attachments/files';
import type { AttachedFile } from '../api/types';
import { t } from '../i18n';
import type { IconName } from '../ui/icons';
import type { Canvas } from './canvas';
import { outline, type Drawn } from './outline';

export const REQUESTS = [
  { id: 'spec', label: t('Spec'), tooltip: t('Write a spec for this drawing'), icon: 'plan', text: 'Write a spec for' },
  { id: 'tasks', label: t('Tasks'), tooltip: t('Propose tasks to build this drawing'), icon: 'board', text: 'Propose tasks to build' },
] as const satisfies { id: string; label: string; tooltip: string; icon: IconName; text: string }[];
export type Request = typeof REQUESTS[number]['id'];

/** The beginning of a message that asks for it, about the whole drawing or the selected shapes. */
export const beginning = (what: Request, name: string, selection: boolean) =>
  `${REQUESTS.find((r) => r.id === what)!.text} ${selection ? 'the selected shapes of' : 'what is in'} the drawing “${name}”. `;

/** Asks an agent to draw. The program that it runs in finds the drawing by its name. */
export const toDraw = (name: string, isEmpty: boolean) => (words: string) => `${isEmpty ? 'Draw this in' : 'Change'} the drawing “${name}”: ${words}`;

/** Hands a drawing to the server, or only these shapes of it. */
export async function giveDrawing(name: string, canvas: Canvas, only?: readonly string[]): Promise<AttachedFile[]> {
  const drawn = canvas.drawn(only);
  if (!drawn.length) throw new Error(t('The selected shapes were deleted.'));
  const words = outline(only ? `Selected shapes of ${name}` : name, drawn as readonly Drawn[]);
  const file = name.replace(/[\\/:*?"<>|]+/g, ' ').trim() || t('Drawing');
  const picture = await canvas.picture(only);
  return Promise.all([
    keepFile(new File([picture], `${file}.png`, { type: 'image/png' })),
    keepFile(new File([words], `${file}.md`, { type: 'text/markdown' })),
  ]);
}
