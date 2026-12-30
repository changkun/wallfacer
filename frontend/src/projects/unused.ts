// The projects in which nothing has happened for a month. Nothing keeps when a project was used
// last; it follows from its newest chat, its newest task and the day it was made. An archived task
// and a note are not known here, so whoever lists these keeps them within reach.
import { computed, watch } from 'vue';
import type { Project } from '../api/types';
import { useChatStore } from '../chat/chats';
import { instant } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { useNow } from '../lib/useNow';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { FIRST, useProjectsStore } from './projects';

const DAY_MS = 24 * 60 * 60_000;
const DAYS = 30;
// With the workspace after it.
const KEY = 'wallfacer-unused-projects:';

function found(workspace: string): string[] {
  try { return JSON.parse(getStored(KEY + workspace) ?? '[]') as string[]; } catch { return []; }
}

export function useUnusedProjects() {
  const workspace = useOpenWorkspaceStore();
  const projects = useProjectsStore();
  const tasks = useTaskStore();
  const chats = useChatStore();
  const now = useNow();
  const today = computed(() => Math.floor(now.value / DAY_MS));

  const usedAt = computed(() => {
    const at = new Map<string, number>();
    const use = (project: string | undefined, when: string | undefined) => at.set(project ?? FIRST, Math.max(at.get(project ?? FIRST) ?? 0, instant(when) || 0));
    for (const p of projects.open) use(p.id, p.created);
    for (const t of tasks.tasks) use(t.project, t.updated_at);
    for (const c of chats.chats) use(c.project, c.updated);
    return at;
  });
  const known = computed(() => tasks.loaded && !!chats.list.data.value);
  const isUnused = ({ id }: Project) => { const at = usedAt.value.get(id); return id !== FIRST && !!at && today.value - Math.floor(at / DAY_MS) > DAYS; };
  // Those of the last visit until all is loaded, so that no row goes away then.
  const ids = computed(() => (known.value ? projects.open.filter(isUnused).map((p) => p.id) : found(workspace.id)));
  watch([known, ids], () => { if (known.value) setStored(KEY + workspace.id, JSON.stringify(ids.value)); }, { immediate: true });
  return ids;
}
