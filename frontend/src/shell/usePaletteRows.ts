// The rows of the search in their groups: what needs the person while nothing
// is typed, and what answers the text by its type afterwards.
import { computed, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import type { Task } from '../api/types';
import { useAction } from '../ui/action';
import type { IconName } from '../ui/icons';
import { keysOf, type ShortcutId } from '../ui/shortcuts';
import { ago, elapsed, instant, listed } from '../lib/format';
import { GLYPH, TASK_STATUS } from '../lib/labels';
import { workspaceSettings } from '../lib/links';
import { isWorking } from '../lib/taskStatus';
import { PHONE, useMedia } from '../lib/useSize';
import { useChatWindowStore } from '../chat/chatWindow';
import { useProjectHere } from '../projects/here';
import { FIRST, useProjectsStore } from '../projects/projects';
import { needsPerson, reasonOf } from '../task/now';
import { useDockStore } from '../terminal/dock';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { PAGES } from './nav';
import { useNewChat } from './newChat';
import { useNewTask } from './newTask';
import { find, type PaletteRow, type PaletteSource } from './palette';
import { useAgentSource, useArtifactSource, useChatSource, useDocSource, useEventSource, useFileSource, useNoteSource, useProjectSource, useSpecSource } from './paletteSources';
import { usePaletteTasks } from './paletteTasks';
import { useServerSearch } from './useServerSearch';
import { t } from '../i18n';

export interface PaletteGroup {
  title: string;
  rows: PaletteRow[];
  /** How many there are, when the group does not show all of them. */
  of?: number;
}

export const PALETTE_TYPES = [
  { id: 'all', label: t('All') }, { id: 'tasks', label: t('Tasks') }, { id: 'projects', label: t('Projects') }, { id: 'chats', label: t('Chats') }, { id: 'specs', label: t('Specs') },
  { id: 'files', label: t('Files') }, { id: 'artifacts', label: t('Artifacts') }, { id: 'routines', label: t('Routines') }, { id: 'agents', label: t('Agents') },
  { id: 'notes', label: t('Notes') }, { id: 'events', label: t('Events') }, { id: 'docs', label: t('Docs') },
] as const;
export type PaletteType = typeof PALETTE_TYPES[number]['id'];

const OF_ONE_TYPE = 50;
const OF_EACH = 8;
const WAITING = 6;
const RECENT = 5;

const group = (title: string, rows: PaletteRow[], total = rows.length): PaletteGroup => ({ title, rows, of: total > rows.length ? total : undefined });

/** For as long as the search is open; a new one asks the server again. */
export function usePaletteRows(text: Ref<string>, type: Ref<PaletteType>) {
  const router = useRouter();
  const workspaces = useWorkspacesStore();
  const workspace = useOpenWorkspaceStore();
  const ui = useUiStore();
  const newTask = useNewTask();
  const newChat = useNewChat();
  const chatWindow = useChatWindowStore();
  const dock = useDockStore();
  const projects = useProjectsStore();
  const here = useProjectHere();
  const opening = useAction((id: string) => workspaces.activate(id), { failed: t('The workspace was not opened.') });

  const now = Date.now();
  const phone = useMedia(PHONE);
  const query = computed(() => text.value.trim());
  const server = useServerSearch(query, type);
  const { taskSource, routineSource, tasks, row: taskRow, changed } = usePaletteTasks(server.tasks.found, now);
  const chats = useChatSource(now);
  const noteSource = useNoteSource(server.notes, () => query.value, now);
  const eventSource = useEventSource(server.events, () => query.value, now);
  const docSource = useDocSource(server.docs.found);
  const sources: PaletteSource[] = workspaces.activeId
    ? [taskSource, useProjectSource(), chats.source, useSpecSource(), useFileSource(), useArtifactSource(now), routineSource, useAgentSource(), noteSource, eventSource, docSource]
    : [docSource];

  // --- Commands, pages and workspaces ---------------------------------------------

  const command = (id: string, title: string, icon: IconName, run: () => unknown, key?: ShortcutId): PaletteRow =>
    ({ id: `command-${id}`, title, icon, run, keys: key && keysOf(key) });
  /** The project that the page is about, unless New chat is in it anyway or no chat can begin there. */
  const chatsIn = computed(() => projects.open.find((p) => p.id !== FIRST && p.id === here.value));
  /** Where most work begins; they are offered before anything is typed. */
  const beginnings = computed<PaletteRow[]>(() => [
    ...(workspaces.activeId ? [
      command('new-task', t('New task'), 'add', newTask, 'newTask'),
      command('new-chat', t('New chat'), 'compose', () => newChat(), 'newChat'),
      ...(chatsIn.value ? [command('new-chat-here', t('New chat in {0}', chatsIn.value.name), 'compose', () => newChat(chatsIn.value!.id))] : []),
    ] : []),
    { ...command('open-folder', t('Open folder…'), 'folder', () => ui.openFolder()), also: [t('New workspace')] },
  ]);
  const commands = computed<PaletteRow[]>(() => [
    ...beginnings.value,
    ...(workspaces.activeId ? [command('new-project', t('New project…'), 'add', () => { projects.editing = {}; })] : []),
    ...PAGES.map((p) => command(`page-${p.id}`, p.label, p.icon, () => router.push(p.to))),
    ...(workspaces.activeId ? [command('terminal', dock.terminalOpen ? t('Close terminal') : t('Open terminal'), 'terminal', () => dock.toggleTerminal(), 'terminal')] : []),
    ...(!workspaces.activeId || chatWindow.pageHasChat ? [] : [command('chat', chatWindow.open ? t('Close chat window') : t('Open chat window'), 'chat-window', () => chatWindow.toggle(), 'chat')]),
    ...workspaces.workspaces.filter((w) => !workspaces.isActive(w.id) && w.folders.length)
      .map((w) => command(`workspace-${w.id}`, t('Open workspace {0}', workspaces.nameOf(w.id)), 'folder', () => opening.run(w.id))),
    ...(workspaces.activeId ? [command('workspace-settings', t('Workspace settings'), 'settings', () => router.push(workspaceSettings()))] : []),
    command('system-prompts', t('Instructions'), 'edit', () => router.push('/settings?tab=prompts')),
    ...(phone.value ? [] : [{ ...command('shortcuts', t('Shortcuts'), 'keyboard', () => { ui.showShortcuts = true; }, 'help'), also: [t('Keyboard shortcuts')] }]),
  ]);

  // --- Groups -----------------------------------------------------------------------

  /**
   * What needs the person, what goes on, and what was changed last. The heading says the state, and
   * so a row says why a task waits, and for how long it has been running.
   */
  function overview(): PaletteGroup[] {
    const things = [
      ...tasks.value.map((t) => ({ at: instant(changed(t)), needs: needsPerson(t), runs: isWorking(t), row: () => rowNow(t) })),
      ...chats.chats.value.map((c) => ({ at: instant(c.updated), needs: false, runs: chats.answers(c), row: () => chats.row(c) })),
    ].sort((a, b) => (b.at || 0) - (a.at || 0));
    const waiting = things.filter((t) => t.needs);
    const first = (all: typeof things, limit: number) => all.slice(0, limit).map((t) => t.row());
    return [
      group(TASK_STATUS.waiting.label, first(waiting, WAITING), waiting.length),
      group(GLYPH.run, things.filter((t) => t.runs).map((t) => t.row())),
      group(t('Recent'), first(things.filter((t) => !t.needs && !t.runs), RECENT)),
      group(t('Actions'), beginnings.value),
    ];
  }
  function rowNow(task: Task): PaletteRow {
    const row = taskRow(task);
    if (needsPerson(task)) return { ...row, context: `${reasonOf(task, now, workspace.state?.workspace.turns_alone ?? 0).text} · ${ago(changed(task), now)}` };
    return isWorking(task) ? { ...row, context: elapsed(task.started_at ?? changed(task), null, now) } : row;
  }

  function groupOf(source: PaletteSource, limit: number): PaletteGroup {
    const rows = source.rows(query.value, limit);
    return group(source.label, rows, query.value ? undefined : source.total());
  }

  /**
   * All that answers the text. Whoever types the beginning of a command wants it, so it is what
   * Enter runs. The docs have most words, and are the last.
   */
  function answersToAll(): PaletteGroup[] {
    const actions = group(t('Actions'), find(commands.value, query.value, OF_EACH, (c) => ({ name: c.title, text: c.also })));
    const named = actions.rows.some((r) => r.title.toLowerCase().startsWith(query.value.toLowerCase()));
    const things = sources.filter((s) => s !== docSource).map((s) => groupOf(s, OF_EACH));
    return [...(named ? [actions, ...things] : [...things, actions]), groupOf(docSource, OF_EACH)];
  }

  const groups = computed<PaletteGroup[]>(() => {
    const all = type.value !== 'all' ? sources.filter((s) => s.id === type.value).map((s) => groupOf(s, OF_ONE_TYPE))
      : query.value ? answersToAll() : overview();
    return all.filter((g) => g.rows.length > 0);
  });

  // --- What is not there --------------------------------------------------------------

  /** The sources that the groups are made of now. */
  const asked = computed(() => {
    if (type.value !== 'all') return sources.filter((s) => s.id === type.value);
    return query.value || !workspaces.activeId ? sources : [taskSource, chats.source];
  });
  const answers = computed(() => [
    { ...server.tasks, what: t('archived tasks'), of: [taskSource, routineSource] },
    { ...server.notes, what: t('notes'), of: [noteSource] },
    { ...server.events, what: t('events'), of: [eventSource] },
    { ...server.docs, what: t('docs'), of: [docSource] },
  ].filter((a) => a.of.some((s) => asked.value.includes(s))));

  const problems = computed(() => {
    const unsearched = query.value ? answers.value.filter((a) => a.state.value === 'failed').map((a) => a.what) : [];
    return [
      ...asked.value.filter((s) => s.error()).map((s) => t('The {0} could not be loaded. {1}', s.label.toLowerCase(), s.error())),
      ...(unsearched.length ? [t('Could not search {0}. The server did not respond.', listed(unsearched))] : []),
    ];
  });

  /** Whether there may be rows in a moment. */
  const looking = computed(() => !groups.value.length && (asked.value.some((s) => s.loading()) || answers.value.some((a) => a.state.value === 'asking')));
  /** What stands in the place of the rows when there are none. */
  const nothing = computed(() => {
    if (groups.value.length || looking.value || problems.value.length) return '';
    return query.value ? t('No results for “{0}”.', query.value) : asked.value[0].none;
  });

  return { query, groups, problems, looking, nothing };
}
