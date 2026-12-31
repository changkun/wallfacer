// What was changed last in a project, to go on with: its chats, specs and notes, and its finished
// tasks. The tasks that wait or run are listed beside the chat.
import { computed, onMounted, ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import { useChatStates } from '../chat/outcome';
import { useChatStore } from '../chat/chats';
import { t } from '../i18n';
import { dayNamedBy } from '../lib/days';
import { DAY, date, dayName, instant, sinceDay } from '../lib/format';
import type { Glyph } from '../lib/labels';
import { noteLink, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useNoteList } from '../notes/noteList';
import { nameOf } from '../plan/specStatus';
import { isArchived } from '../plan/tree';
import { useSpecLink } from '../plan/useSpecLink';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { stateOf } from '../task/state';
import type { IconName } from '../ui/icons';
import type { PageSign } from '../ui/pageSign';
import { FIRST } from './projects';

export interface Recent {
  id: string;
  name: string;
  /** What it is. A task has its state in place of an icon. */
  kind: string;
  icon?: IconName;
  glyph?: Glyph;
  to: RouteLocationRaw;
  at: number;
  /** When it was changed, in a word or two. */
  since: string;
  sign?: PageSign;
}

const MOST = 6;

/** Of a spec only the day is known. */
const sinceNamedDay = (day: number, now: number) => (day > now - 2 * DAY ? dayName(day, now) : date(day, now));

/** The latest first, with the place where a chat is opened. Empty in a project in which nothing was done yet, and undefined until that is known. */
export function useRecent(project: () => string, chatAt: (id: string) => RouteLocationRaw) {
  const chats = useChatStore();
  const tasks = useTaskStore();
  const specs = useSpecStore();
  const { list: notes } = useNoteList(ref(''));
  const linkOf = useSpecLink();
  const chatState = useChatStates();
  const now = useNow();
  onMounted(() => { if (!specs.loaded) void specs.fetchTree(); });

  const isOurs = (of: string | undefined) => (of ?? FIRST) === project();
  function signOf(chat: string): PageSign | undefined {
    const state = chatState(chat);
    return state?.is && { text: state.text, runs: state.is === 'runs', waits: state.is === 'waits' };
  }

  const all = computed((): Recent[] => [
    // One about the text of a task is found at the task.
    ...chats.chats.filter((c) => isOurs(c.project) && c.mode !== 'task').map((c) => ({
      id: `chat ${c.id}`, name: chats.nameOf(c.id), kind: t('Chat'), icon: 'chat' as const, to: chatAt(c.id), at: instant(c.updated) || 0, since: sinceDay(c.updated, now.value), sign: signOf(c.id),
    })),
    ...tasks.tasks.filter((task) => isOurs(task.project) && task.status === 'done' && !task.archived).map((task) => ({
      id: `task ${task.id}`, name: taskName(task), kind: stateOf(task).label, glyph: stateOf(task).glyph, to: taskLink(task.id), at: instant(task.updated_at) || 0, since: sinceDay(task.updated_at, now.value),
    })),
    ...specs.tree.filter((spec) => isOurs(spec.project) && !isArchived(spec)).map((spec) => ({
      id: `spec ${spec.workspace} ${spec.path}`, name: nameOf(spec), kind: t('Spec'), icon: 'plan' as const, to: linkOf(spec.path, spec.workspace), at: dayNamedBy(spec.spec.updated) || 0, since: sinceNamedDay(dayNamedBy(spec.spec.updated), now.value),
    })),
    ...(notes.data.value ?? []).filter((note) => isOurs(note.project)).map((note) => ({
      id: `note ${note.id}`, name: note.name, kind: t('Note'), icon: 'notes' as const, to: noteLink(note.id), at: instant(note.at) || 0, since: sinceDay(note.at, now.value),
    })),
  ]);
  /** Known once every list has come, or has failed, which its own page says. */
  const isKnown = computed(() => (chats.list.data.value !== undefined || !!chats.list.error.value) && (tasks.loaded || !!tasks.error)
    && (specs.loaded || !!specs.error) && (notes.data.value !== undefined || !!notes.error.value));
  return computed(() => (isKnown.value ? all.value.toSorted((a, b) => b.at - a.at).slice(0, MOST) : undefined));
}
