// What can be done with a chat, for the menu beside its name wherever that stands. To give it another
// name is up to the place that has the name.
import { computed } from 'vue';
import { cost, count, percent } from '../lib/format';
import { hueOfProject, useProjectsStore } from '../projects/projects';
import { useAction } from '../ui/action';
import type { MenuItem } from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { useChatStore } from './chats';
import { entriesOf } from './entries';
import { sumUsage } from './turn';

const MOVE = 'move ';
export type ChatAction = 'cost' | 'rename' | 'archive' | 'clear' | `${typeof MOVE}${string}`;

/** What the answers of a chat have cost, as far as its messages are here. The conversation asks for them, and here they are only read. */
export function useChatCost(id: () => string) {
  const chats = useChatStore();
  const entries = computed(() => entriesOf(chats.known(id())?.history.data.value ?? [], []));
  const used = computed(() => sumUsage(entries.value.map((e) => e.turn?.usage ?? null)));
  return {
    text: computed(() => (used.value.answers ? cost(used.value.cost) : '')),
    title: computed(() => [
      `${count(used.value.input)} input tokens`,
      `${count(used.value.cacheRead)} cached input tokens (${percent(used.value.cached)})`,
      `${count(used.value.cacheWrite)} written to the cache`,
      `${count(used.value.output)} output tokens, thinking included`,
      cost(used.value.cost),
    ].join('\n')),
  };
}

export function useChatActions() {
  const chats = useChatStore();
  const dialog = useDialogStore();
  const projects = useProjectsStore();

  const key = (id: string) => id;
  const clearing = useAction((id: string) => chats.clear(id), { failed: 'The chat was not cleared.', key });
  const archiving = useAction((id: string) => chats.setArchived(id, true), {
    failed: 'The chat was not archived.', done: (_, id) => `“${chats.nameOf(id)}” was archived.`, undo: (_, id) => chats.setArchived(id, false), key,
  });
  const moving = useAction(async (id: string, to: string) => {
    await projects.take(to, { chats: [id] });
    await chats.list.reload();
  }, { failed: 'The project was not changed.', done: (_, id, to) => `“${chats.nameOf(id)}” is in ${projects.nameOf(to)} now.`, key });

  /** One that waits for an answer has to be stopped first. */
  function items(id: string, { spent = '', move = false }: { /** What it has cost, where that stands nowhere else. */ spent?: string; move?: boolean } = {}): MenuItem<ChatAction>[] {
    const answering = chats.isAnswering(id);
    const hint = answering ? 'Stop the answer first' : undefined;
    const chat = chats.find(id);
    // One about a task goes with the task.
    const others = move && chat && !chat.task_id ? projects.open.filter((p) => p.id !== (chat.project ?? '')) : [];
    return [
      ...(spent ? [{ id: 'cost', label: 'Cost', hint: spent, icon: 'analytics', disabled: true } as const] : []),
      { id: 'rename', label: 'Rename', icon: 'edit' },
      { id: 'archive', label: 'Archive', icon: 'archive', disabled: answering, hint },
      ...others.map((p, i) => ({ id: `${MOVE}${p.id}` as const, label: `Move to ${p.name}`, mark: { name: p.name, hue: hueOfProject(p.id) }, separated: !i })),
      { id: 'clear', label: 'Clear', icon: 'trash', danger: true, separated: true, disabled: answering || chats.known(id)?.history.data.value?.length === 0, hint },
    ];
  }

  async function act(id: string, what: ChatAction) {
    if (what.startsWith(MOVE)) { void moving.run(id, what.slice(MOVE.length)); return; }
    if (what === 'archive') { void archiving.run(id); return; }
    if (what !== 'clear') return;
    const sure = await dialog.confirm({
      title: 'Clear chat?', message: `All messages in “${chats.nameOf(id)}” will be permanently deleted, and the agent loses their context.`,
      confirmLabel: 'Clear', danger: true,
    });
    if (sure) void clearing.run(id);
  }
  return { items, act, busy: (id: string) => clearing.busy(id) || archiving.busy(id) || moving.busy(id) };
}
