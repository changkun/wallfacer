// What an agent gets of a drawing, and what it can be asked to make of it. The drawing goes
// with the message as a picture and in words.
import { keepFile } from '../attachments/files';
import type { AttachedFile } from '../api/types';
import type { IconName } from '../ui/icons';
import type { Canvas } from './canvas';
import { outline, type Drawn } from './outline';

export const REQUESTS = [
  { id: 'spec', label: 'Write a spec', icon: 'plan', text: 'Write a spec for what is in the drawing' },
  { id: 'tasks', label: 'Propose tasks', icon: 'board', text: 'Propose tasks to build what is in the drawing' },
] as const satisfies { id: string; label: string; icon: IconName; text: string }[];
export type Request = typeof REQUESTS[number]['id'];

/** The beginning of a message that asks for it. */
export const beginning = (what: Request, name: string) => `${REQUESTS.find((r) => r.id === what)!.text} “${name}”. `;

/** Hands a drawing to the server, or what is selected in it. */
export async function giveDrawing(name: string, canvas: Canvas): Promise<AttachedFile[]> {
  const words = outline(name, canvas.meant() as readonly Drawn[]);
  const file = name.replace(/[\\/:*?"<>|]+/g, ' ').trim() || 'Drawing';
  const picture = await canvas.picture();
  return Promise.all([
    keepFile(new File([picture], `${file}.png`, { type: 'image/png' })),
    keepFile(new File([words], `${file}.md`, { type: 'text/markdown' })),
  ]);
}
