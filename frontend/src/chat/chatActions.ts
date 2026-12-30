// What can be done with a chat, for the menu beside its name wherever that stands. To give it another
// name is up to the place that has the name.
import { computed } from 'vue';
import { t } from '../i18n';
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
      t('{0} input tokens', count(used.value.input)),
      t('{0} cached input tokens ({1})', count(used.value.cacheRead), percent(used.value.cached)),
      t('{0} written to the cache', count(used.value.cacheWrite)),
      t('{0} output tokens, thinking included', count(used.value.output)),
      cost(used.value.cost),
    ].join('\n')),
  };
}

export function useChatActions() {
  const chats = useChatStore();
  const dialog = useDialogStore();
  const projects = useProjectsStore();

  const key = (id: string) => id;
  const clearing = useAction((id: string) => chats.clear(id), { failed: t('The chat was not cleared.'), key });
  const archiving = useAction((id: string) => chats.setArchived(id, true), {
    failed: t('The chat was not archived.'), done: (_, id) => t('“{0}” was archived.', chats.nameOf(id)), undo: (_, id) => chats.setArchived(id, false), key,
  });
  const moving = useAction(async (id: string, to: string) => {
    await projects.take(to, { chats: [id] });
    await chats.list.reload();
  }, { failed: t('The project was not changed.'), done: (_, id, to) => t('“{0}” is in {1} now.', chats.nameOf(id), projects.nameOf(to)), key });

  /** One that waits for an answer has to be stopped first. */
  function items(id: string, { spent = '', move = false }: { /** What it has cost, where that stands nowhere else. */ spent?: string; move?: boolean } = {}): MenuItem<ChatAction>[] {
    const answering = chats.isAnswering(id);
    const hint = answering ? t('Stop the answer first') : undefined;
    const chat = chats.find(id);
    // One about a task goes with the task.
    const others = move && chat && !chat.task_id ? projects.open.filter((p) => p.id !== (chat.project ?? '')) : [];
    return [
      ...(spent ? [{ id: 'cost', label: t('Cost'), hint: spent, icon: 'analytics', disabled: true } as const] : []),
      { id: 'rename', label: t('Rename'), icon: 'edit' },
      { id: 'archive', label: t('Archive'), icon: 'archive', disabled: answering, hint },
      ...others.map((p, i) => ({ id: `${MOVE}${p.id}` as const, label: t('Move to {0}', p.name), mark: { name: p.name, hue: hueOfProject(p.id) }, separated: !i })),
      { id: 'clear', label: t('Clear'), icon: 'trash', danger: true, separated: true, disabled: answering || chats.known(id)?.history.data.value?.length === 0, hint },
    ];
  }

  async function act(id: string, what: ChatAction) {
    if (what.startsWith(MOVE)) { void moving.run(id, what.slice(MOVE.length)); return; }
    if (what === 'archive') { void archiving.run(id); return; }
    if (what !== 'clear') return;
    const sure = await dialog.confirm({
      title: t('Clear chat?'), message: t('All messages in “{0}” will be permanently deleted, and the agent loses their context.', chats.nameOf(id)),
      confirmLabel: t('Clear'), danger: true,
    });
    if (sure) void clearing.run(id);
  }
  return { items, act, busy: (id: string) => clearing.busy(id) || archiving.busy(id) || moving.busy(id) };
}
