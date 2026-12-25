// The rows of the search, from everything a person may look for: tasks,
// commands and pages, workspaces, specs and docs.
import { computed, ref, watch, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { TaskSearchResult } from '../api/types.gen';
import type { Task } from '../api/types';
import { useAction } from '../ui/action';
import type { IconName } from '../ui/icons';
import { hint, type ShortcutId } from '../ui/shortcuts';
import { ago, instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { orderTags } from '../board/tagBadge';
import { BOARD, taskLink } from '../lib/links';
import { useSpecStore } from '../stores/specs';
import { useChatWindowStore } from '../chat/chatWindow';
import { specStatusPill } from '../plan/specStatus';
import { useSpecLink } from '../plan/useSpecLink';
import { docIndex } from '../docs/docIndex';
import { STEPS, TASK_ACTIONS, actionsFor, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import { useDockStore } from '../terminal/dock';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { NAV_GROUPS } from './nav';
import { find } from './palette';

export interface PaletteRow {
  id: string;
  title: string;
  icon?: IconName;
  pill?: { label: string; class: string };
  meta?: string;
  /** Text around what was found; the server has escaped it and marked the match. */
  snippetHtml?: string;
  snippet?: string;
  run: () => unknown;
  /** Other words that find it. */
  also?: string[];
  /** What else can be done with it. */
  more?: { id: string; label: string; title?: string; run: () => unknown }[];
}
export interface PaletteGroup { title: string; rows: PaletteRow[] }

type FoundTask = Task & Partial<Pick<TaskSearchResult, 'snippet' | 'matched_field'>>;
interface FoundDoc { slug: string; title: string; snippet?: string }

const WAIT_MS = 200;

export function usePaletteRows(query: Ref<string>, open: () => boolean) {
  const router = useRouter();
  const tasks = useTaskStore();
  const specStore = useSpecStore();
  const specLink = useSpecLink();
  const workspaces = useWorkspacesStore();
  const ui = useUiStore();
  const chat = useChatWindowStore();
  const dock = useDockStore();
  const taskActions = useTaskActions();
  const opening = useAction((id: string) => workspaces.activate(id), { failed: 'The workspace was not opened.' });

  // The server also finds archived tasks and text inside the docs.
  const foundTasks = ref<FoundTask[]>([]);
  const foundDocs = ref<FoundDoc[]>([]);
  const failed = ref(false);
  watch([query, open], ([text, isOpen], _, onCleanup) => {
    foundTasks.value = [];
    foundDocs.value = [];
    failed.value = false;
    if (!isOpen || [...text.trim()].length < 2) return;
    const asking = new AbortController();
    const timer = setTimeout(async () => {
      const q = new URLSearchParams({ q: text.trim() });
      const [inTasks, inDocs] = await Promise.allSettled([
        api<FoundTask[] | null>('GET', `/api/tasks/search?${q}`, undefined, asking.signal),
        api<FoundDoc[] | null>('GET', `/api/docs-search?${q}`, undefined, asking.signal),
      ]);
      if (asking.signal.aborted) return;
      if (inTasks.status === 'fulfilled') foundTasks.value = inTasks.value ?? [];
      if (inDocs.status === 'fulfilled') foundDocs.value = inDocs.value ?? [];
      failed.value = inTasks.status === 'rejected' || inDocs.status === 'rejected';
    }, WAIT_MS);
    onCleanup(() => { clearTimeout(timer); asking.abort(); });
  });

  function taskRow(task: FoundTask): PaletteRow {
    const { label, tone } = task.kind === 'routine' ? { label: 'Routine', tone: 'neutral' } : TASK_STATUS[task.status];
    // Tags are stored in a form that is not for reading.
    const byTag = task.matched_field === 'tags';
    const tabs = task.status === 'backlog' ? [] : [{ id: 'changes', label: 'Changes' }, { id: 'timeline', label: 'Timeline' }];
    return {
      id: `task-${task.id}`,
      title: taskName(task),
      pill: { label: task.archived ? 'Archived' : label, class: `pill-${tone}` },
      meta: `${task.id.slice(0, 8)} · ${ago(task.updated_at || task.created_at, Date.now())}`,
      snippetHtml: byTag ? undefined : task.snippet,
      snippet: byTag ? orderTags(task.tags ?? []).map((t) => t.label).join(', ') : task.title ? task.prompt?.slice(0, 180) : undefined,
      run: () => router.push(taskLink(task.id)),
      more: [
        ...actionsFor(task).filter((id) => STEPS.has(id) || id === 'sync').map((id) => ({
          id, label: TASK_ACTIONS[id].label, title: TASK_ACTIONS[id].title, run: () => taskActions.run(task, id),
        })),
        ...tabs.map((t) => ({ id: t.id, label: t.label, title: `Open the task at ${t.label}`, run: () => router.push(taskLink(task.id, t.id)) })),
      ],
    };
  }

  const recent = computed(() =>
    [...tasks.tasks].sort((a, b) => instant(b.updated_at || b.created_at) - instant(a.updated_at || a.created_at)));

  const commands = computed<PaletteRow[]>(() => {
    const command = (id: string, title: string, icon: IconName, run: () => unknown, key?: ShortcutId): PaletteRow =>
      ({ id: `command-${id}`, title, icon, run, meta: key && hint(key) });
    return [
      ...(workspaces.activeId ? [command('new-task', 'New task', 'add', () => { ui.newTask = true; return router.push(BOARD); }, 'newTask')] : []),
      ...NAV_GROUPS.flatMap((g) => g.items).map((p) => command(`page-${p.id}`, p.label, p.icon, () => router.push(p.to))),
      command('terminal', dock.terminalOpen ? 'Close the terminal' : 'Open the terminal', 'terminal', () => dock.toggleTerminal(), 'terminal'),
      ...(chat.pageHasChat ? [] : [command('chat', chat.open ? 'Close the chat window' : 'Open the chat window', 'chat', () => chat.toggle(), 'chat')]),
      ...workspaces.workspaces.filter((w) => !workspaces.isActive(w.id) && w.folders.length)
        .map((w) => command(`workspace-${w.id}`, `Open the workspace ${workspaces.nameOf(w.id)}`, 'folder', () => opening.run(w.id))),
      { ...command('open-folder', 'Open a folder…', 'folder', () => ui.openFolder()), also: ['New workspace'] },
      ...(workspaces.activeId ? [command('workspace-settings', 'Settings of this workspace', 'settings', () => { ui.editWorkspaceId = workspaces.activeId; })] : []),
      command('system-prompts', 'System prompts', 'edit', () => { ui.showSystemPrompts = true; }),
      command('shortcuts', 'Keyboard shortcuts', 'keyboard', () => { ui.showShortcuts = true; }, 'help'),
    ];
  });

  const groups = computed<PaletteGroup[]>(() => {
    const q = query.value;
    const typed = q.trim() !== '';
    const here = find(recent.value, q, typed ? 8 : 5, (t) => ({ name: taskName(t), text: [t.prompt ?? '', t.id.slice(0, 8)] }));
    const shown = new Set(here.map((t) => t.id));
    const specs = typed ? find(specStore.tree.filter((n) => n.spec), q, 6, (n) => ({ name: n.spec.title || n.path, text: [n.path] })) : [];
    const docs = foundDocs.value.length ? foundDocs.value.slice(0, 6) : typed ? find(docIndex, q, 6, (d) => ({ name: d.title })) : [];
    return [
      { title: 'Tasks', rows: here.map(taskRow) },
      { title: 'More tasks', rows: foundTasks.value.filter((t) => !shown.has(t.id)).slice(0, 8).map(taskRow) },
      { title: 'Commands', rows: find(commands.value, q, typed ? 8 : 99, (c) => ({ name: c.title, text: c.also })) },
      {
        title: 'Specs',
        rows: specs.map((n): PaletteRow => ({
          id: `spec-${n.workspace}-${n.path}`, title: n.spec.title || n.path, meta: n.path, run: () => router.push(specLink(n.path, n.workspace)),
          pill: n.spec.status ? { label: n.spec.status, class: specStatusPill(n.spec.status) } : undefined,
        })),
      },
      {
        title: 'Docs',
        rows: docs.map((d): PaletteRow => ({
          id: `doc-${d.slug}`, title: d.title, icon: 'docs', run: () => router.push(`/docs/${d.slug}`),
          snippet: 'snippet' in d ? d.snippet as string : undefined,
        })),
      },
    ].filter((g) => g.rows.length > 0);
  });

  return { groups, failed };
}
