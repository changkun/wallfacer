// What a message is about: a spec, the prompt of a task, or the workspace as a
// whole. On Plan it is what has the focus there; in
// other places it is what the chat was about last. A message that is begun stays about
// the same. The person can choose another spec, and always sees which one it is.
import { defineStore } from 'pinia';
import { computed, reactive, ref, watch, type ComputedRef } from 'vue';
import { useRoute } from 'vue-router';
import { t } from '../i18n';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { chatOfTask, newestFirst } from './chatList';
import { useChatStore } from './chats';
import { NEW, newAbout, taskOfNew } from './talks';

const useChoice = defineStore('chatAbout', () => {
  const specs = useSpecStore();
  const workspace = useOpenWorkspaceStore();
  const chats = useChatStore();
  /** The specs that were chosen by hand; '' is the workspace. */
  const chosen = reactive(new Map<string, string>());
  /** The task with the focus whose chat the person has left for another one. */
  const left = ref('');
  function forget() { chosen.clear(); left.value = ''; }
  watch(() => [specs.focusedSpecPath, specs.focusedTaskId], forget, { flush: 'sync' });
  watch([() => workspace.id, () => workspace.foldersKey], () => { forget(); void specs.fetchTree(); });
  // An answer may have written a spec.
  watch(() => chats.running, (_, before) => { if (before) void specs.fetchTree(); });
  return { chosen, left };
});

/** The spec or the task that the page on screen shows. */
function useFocus() {
  const route = useRoute();
  const specs = useSpecStore();
  const spec = computed(() => (route.path === '/plan' ? specs.focusedSpecPath : ''));
  const task = computed(() => (route.path === '/plan' ? specs.focusedTaskId : ''));
  return { spec, task };
}

/**
 * The chat that the window shows. While Plan shows the prompt of a task it is
 * the chat about this prompt, which is made with its first message.
 */
export function useWindowChat() {
  const chats = useChatStore();
  const choice = useChoice();
  const focus = useFocus();

  const key = computed(() => {
    const task = focus.task.value;
    if (!task || choice.left === task) return chats.open;
    return chatOfTask(chats.chats, task)?.id ?? newAbout(task);
  });
  function choose(to: string) {
    choice.left = focus.task.value;
    chats.choose(to);
  }

  /** Shows the chat about what the page has: the open one, else the last one about the same spec, else a new one. */
  function showAbout(spec: string): string {
    const about = newestFirst(chats.chats).filter((c) => c.mode !== 'task').map((c) => c.id);
    const fit = spec ? about.filter((id) => (chats.kept(id).writtenFor ?? chats.kept(id).spec) === spec) : about;
    const to = fit.includes(chats.open) ? chats.open : (spec && fit[0]) || NEW;
    if (to !== chats.open) choose(to);
    return to;
  }
  /** The person has opened the window, over what the page shows. */
  function onOpened() {
    choice.left = '';
    if (key.value === chats.open && focus.spec.value) showAbout(focus.spec.value);
  }
  /** Shows the chat for what another screen wants said. */
  function forSaying(): { key: string; spec: string } {
    if (key.value !== chats.open) return { key: key.value, spec: '' };
    const spec = focus.spec.value;
    return { key: showAbout(spec), spec };
  }
  return { key, choose, onOpened, forSaying };
}

export interface SpecChoice { /** Its path. */ key: string; name: string }

export interface About {
  /** The spec that goes with the next message, or ''. */
  spec: ComputedRef<string>;
  /** The name of the task whose prompt the chat is about, or ''. Such a chat is about nothing else. */
  task: ComputedRef<string>;
  /** The specs to choose from, by their names. A chat about a task has none. */
  choices: ComputedRef<SpecChoice[]>;
  nameOf: (spec: string) => string;
  /** '' is the workspace as a whole. */
  choose: (spec: string) => void;
  /** Hands the choice for a new chat to the chat that was made of it. */
  moved: (from: string, to: string) => void;
}

const specName = (path: string) => (/(^|\/)README\.md$/.test(path) ? t('Roadmap') : t('Unknown spec'));

export function useSpecNames() {
  const specs = useSpecStore();
  // The server takes a path for the first folder that has it.
  const names = computed(() => new Map(specs.tree.toReversed().map((n) => [n.path, n.spec.title || t('Untitled spec')])));
  return { names, nameOf: (path: string) => names.value.get(path) ?? specName(path) };
}

export function useAbout(key: () => string): About {
  const chats = useChatStore();
  const tasks = useTaskStore();
  const specs = useSpecStore();
  const choice = useChoice();
  const focus = useFocus();
  const { names, nameOf } = useSpecNames();

  const taskId = computed(() => taskOfNew(key()) || chats.find(key())?.task_id || '');
  const task = computed(() => {
    if (!taskId.value) return '';
    const known = tasks.find(taskId.value);
    if (known) return taskName(known);
    return (taskId.value === specs.focusedTaskId && specs.focusedTaskTitle) || t('a task');
  });
  const spec = computed(() => {
    if (taskId.value) return '';
    const chosen = choice.chosen.get(key());
    if (chosen !== undefined) return chosen;
    const { spec: kept, writtenFor } = chats.kept(key());
    if (writtenFor !== null) return writtenFor;
    const asked = chats.known(key())?.history.data.value?.findLast((m) => m.role === 'user');
    const last = asked && !chats.waiting(key()).length ? asked.focused_spec ?? '' : kept;
    // One that has been deleted since is not chosen by itself.
    return focus.spec.value || (names.value.has(last) ? last : '');
  });
  const choices = computed(() => (taskId.value ? []
    : [...names.value].map(([key, name]) => ({ key, name })).sort((a, b) => a.name.localeCompare(b.name))));
  function moved(from: string, to: string) {
    const chosen = choice.chosen.get(from);
    if (from === to || chosen === undefined) return;
    choice.chosen.delete(from);
    choice.chosen.set(to, chosen);
  }
  function choose(path: string) {
    choice.chosen.set(key(), path);
    if (chats.kept(key()).writtenFor !== null) chats.keep(key(), { writtenFor: path });
  }
  return { spec, task, choices, nameOf, choose, moved };
}
