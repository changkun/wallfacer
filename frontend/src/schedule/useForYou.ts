// What the person should look at besides their events, over all their workspaces, by kind.
import { computed } from 'vue';
import type { Day } from '../api/types';
import type { Glyph } from '../lib/labels';
import { call } from '../stores/call';
import { useWorkspacesStore } from '../stores/workspaces';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';

export interface Kind {
  id: 'waiting' | 'to_decide' | 'landed';
  name: string;
  /** What a note proposes has no state. */
  glyph?: Glyph;
}
const KINDS: Kind[] = [
  { id: 'waiting', name: 'Waiting', glyph: 'wait' },
  { id: 'to_decide', name: 'Proposals' },
  { id: 'landed', name: 'Merged', glyph: 'done' },
];

const EVERY_MS = 60_000;

export function useForYou() {
  const workspaces = useWorkspacesStore();
  const day = useResource((signal) => call('GET /api/day', { signal }));
  useWhileSeen(day.reload, EVERY_MS);
  return {
    day,
    groups: computed(() => KINDS.map((kind) => ({ kind, items: day.data.value?.[kind.id] ?? [] as Day['waiting'] })).filter(({ items }) => items.length)),
    /** The workspaces of which something is missing. */
    unread: computed(() => (day.data.value?.unread ?? []).map((id) => workspaces.nameOf(id) || 'a workspace')),
  };
}
export type ForYou = ReturnType<typeof useForYou>;
