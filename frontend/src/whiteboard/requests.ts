// What an agent can be asked about a drawing. It gets the drawing as a picture
// and in words, and the person sends the message.
import { keepFile } from '../attachments/files';
import type { Begun } from '../chat/chatWindow';
import type { IconName } from '../ui/icons';
import type { Canvas } from './canvas';
import { outline, type Drawn } from './outline';

export const REQUESTS = [
  { id: 'spec', label: 'Write a spec', icon: 'plan', text: 'Write a spec for what is in the drawing' },
  { id: 'tasks', label: 'Propose tasks', icon: 'board', text: 'Propose tasks to build what is in the drawing' },
  { id: 'ask', label: 'Ask something else', icon: 'chat', text: 'Look at the drawing' },
] as const satisfies { id: string; label: string; icon: IconName; text: string }[];
export type Request = typeof REQUESTS[number]['id'];

/** The beginning of a message about a drawing, or about what is selected in it. */
export async function begin(what: Request, name: string, canvas: Canvas): Promise<Begun> {
  const words = outline(name, canvas.meant() as readonly Drawn[]);
  const file = name.replace(/[\\/:*?"<>|]+/g, ' ').trim() || 'Drawing';
  const picture = await canvas.picture();
  const files = await Promise.all([
    keepFile(new File([picture], `${file}.png`, { type: 'image/png' })),
    keepFile(new File([words], `${file}.md`, { type: 'text/markdown' })),
  ]);
  const { text } = REQUESTS.find((r) => r.id === what)!;
  return { text: `${text} “${name}”. `, files };
}
