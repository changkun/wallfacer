// What an agent gets of a drawing, and what it can be asked to make of it. The drawing goes
// with the message as a picture and in words.
import { keepFile } from '../attachments/files';
import type { AttachedFile } from '../api/types';
import type { IconName } from '../ui/icons';
import type { Canvas } from './canvas';
import { outline, type Drawn } from './outline';

export const REQUESTS = [
  { id: 'spec', label: 'Create spec', of: 'Spec', icon: 'plan', text: 'Write a spec for' },
  { id: 'tasks', label: 'Propose tasks', of: 'Tasks', icon: 'board', text: 'Propose tasks to build' },
] as const satisfies { id: string; label: string; /** What comes of it, where it is made from a part. */ of: string; icon: IconName; text: string }[];
export type Request = typeof REQUESTS[number]['id'];

/** The beginning of a message that asks for it, about the whole drawing or the selected shapes. */
export const beginning = (what: Request, name: string, selection: boolean) =>
  `${REQUESTS.find((r) => r.id === what)!.text} ${selection ? 'the selected shapes of' : 'what is in'} the drawing “${name}”. `;

/** Hands a drawing to the server, or only these shapes of it. */
export async function giveDrawing(name: string, canvas: Canvas, only?: readonly string[]): Promise<AttachedFile[]> {
  const drawn = canvas.drawn(only);
  if (!drawn.length) throw new Error('The selected shapes were deleted.');
  const words = outline(only ? `Selected shapes of ${name}` : name, drawn as readonly Drawn[]);
  const file = name.replace(/[\\/:*?"<>|]+/g, ' ').trim() || 'Drawing';
  const picture = await canvas.picture(only);
  return Promise.all([
    keepFile(new File([picture], `${file}.png`, { type: 'image/png' })),
    keepFile(new File([words], `${file}.md`, { type: 'text/markdown' })),
  ]);
}
