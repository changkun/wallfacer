// Who is at work: an agent for each task in progress, by the name of its task,
// and the person who is signed in.
import type { Task } from '../api/types';
import { taskName } from '../task/dependencies';

export interface PresenceEntry {
  id: string;
  label: string;
  kind: 'agent' | 'self';
}

export function derivePresence(
  inProgress: Pick<Task, 'id' | 'title' | 'prompt'>[],
  me: { name?: string; email?: string } | null,
): PresenceEntry[] {
  const out: PresenceEntry[] = inProgress.map((t) => ({
    id: t.id,
    label: taskName(t),
    kind: 'agent' as const,
  }));
  if (me) {
    out.push({ id: 'self', label: me.name || me.email || 'you', kind: 'self' });
  }
  return out;
}
