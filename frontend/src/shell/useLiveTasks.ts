// Keeps the tasks on screen in step with the server: the stream of changes, and
// a fresh list whenever something may have been missed. The connection of the
// stream also tells whether the server answers at all.
import { t } from '../i18n';
import { onBeforeUnmount, onMounted, onScopeDispose, watch } from 'vue';
import type { BoardRules, Project, Task, TaskCounts, TeamBoardNews, WorkspaceState } from '../api/types';
import { onReturn, useConnection } from '../lib/connection';
import { connState, stayConnected } from '../lib/live';
import { useSse } from '../lib/useSse';
import { useAgentsStore } from '../stores/agents';
import { useConfigStore } from '../stores/config';
import type { AgentAtWork } from '../api/types.gen';
import { usePreviews, type Running } from '../preview/previews';
import { useProductionNews } from '../production/news';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { useTeamStore } from '../team/team';
import { useToastStore } from '../ui/toast';

export function useLiveTasks() {
  const config = useConfigStore();
  const workspace = useOpenWorkspaceStore();
  const workspaces = useWorkspacesStore();
  const tasks = useTaskStore();
  const team = useTeamStore();
  const rules = useRulesStore();
  const previews = usePreviews();
  const agents = useAgentsStore();
  const production = useProductionNews();
  const projects = useProjectsStore();
  const toasts = useToastStore();

  // Also while no workspace is open.
  onScopeDispose(stayConnected());

  useSse({
    url: () => workspace.id && inWorkspace('/tasks/stream'),
    always: true,
    listeners: {
      snapshot: (data) => tasks.replace(data as Task[]),
      'task-updated': (data) => tasks.put(data as Task),
      parts: (data) => tasks.replaceParts(data as Task[]),
      'part-updated': (data) => tasks.put(data as Task),
      'task-deleted': (data) => tasks.remove((data as { id: string }).id),
      workspace: (data) => workspace.tell(data as WorkspaceState),
      rules: (data) => { rules.here = data as BoardRules | null; },
      projects: (data) => projects.tell(data as Project[]),
      team: (data) => team.tell(data as TeamBoardNews | null),
      previews: (data) => { previews.all = data as Running[]; },
      agents: (data) => { agents.all = data as AgentAtWork[]; },
      production: () => { production.tell(); },
      counts: (data) => { workspaces.counts = data as TaskCounts[]; },
    },
    onRefused: (status) => { if (status === 404) void lost(workspace.id); },
  });

  /** Somebody has deleted the workspace meanwhile, perhaps in another tab. */
  async function lost(id: string) {
    const name = workspaces.activeName;
    await workspaces.list();
    if (workspaces.error || !workspaces.isActive(id) || workspaces.workspaces.some((w) => w.id === id)) return;
    toasts.push(t('Workspace {0} was deleted.', name));
    await workspaces.openNext();
  }

  watch(connState, useConnection().now, { immediate: true });
  // It may have been started with other settings.
  onReturn(() => { void config.load(); });

  // A browser may hold back the stream of a tab in the background.
  function onVisible() {
    if (document.visibilityState === 'visible' && workspace.id) void tasks.refresh();
  }
  onMounted(() => document.addEventListener('visibilitychange', onVisible));
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisible);
  });
}
