<script setup lang="ts">
// The name of a chat and what can be done with it. In a small surface the name
// is also the way to the other chats.
import { computed, nextTick, ref, watch } from 'vue';
import { cost, count, percent } from '../lib/format';
import ProjectOf from '../projects/ProjectOf.vue';
import { useProjectsStore } from '../projects/projects';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { barIsTight } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import { useDialogStore } from '../ui/dialog';
import RenameField from '../ui/RenameField.vue';
import { newestFirst } from './chatList';
import { useChatStore } from './chats';
import { entriesOf } from './entries';
import { isNew, NEW } from './talks';
import { sumUsage } from './turn';

const props = defineProps<{ chat: string; switcher?: boolean }>();
const emit = defineEmits<{ choose: [chat: string] }>();

const chats = useChatStore();
const dialog = useDialogStore();
const projects = useProjectsStore();
const name = computed(() => chats.nameOf(props.chat));

const others = computed<MenuItem[]>(() => [
  { id: NEW, label: 'New', icon: 'add' },
  ...newestFirst(chats.shown).map((c, i) => ({
    id: c.id, label: chats.nameOf(c.id), checked: c.id === props.chat, separated: i === 0,
    hint: chats.isAnswering(c.id) ? 'Answering' : chats.known(c.id)?.unread ? 'Unread' : undefined,
  })),
]);

// One about a task goes with the task.
const movable = computed(() => projects.several && !props.switcher && !chats.find(props.chat)?.task_id);

// The messages are asked for by the conversation; here they are only read.
const entries = computed(() => entriesOf(chats.known(props.chat)?.history.data.value ?? [], []));
const used = computed(() => sumUsage(entries.value.map((e) => e.turn?.usage ?? null)));
const usedLong = computed(() => [
  `${count(used.value.input)} input tokens`,
  `${count(used.value.cacheRead)} cached input tokens (${percent(used.value.cached)})`,
  `${count(used.value.cacheWrite)} written to the cache`,
  `${count(used.value.output)} output tokens, thinking included`,
  cost(used.value.cost),
].join('\n'));

const renaming = ref(false);
const bar = ref<HTMLElement | null>(null);
watch(() => props.chat, () => { renaming.value = false; });
const clearing = useAction((id: string) => chats.clear(id), { failed: 'The chat was not cleared.' });
const archiving = useAction((id: string) => chats.setArchived(id, true), {
  failed: 'The chat was not archived.', done: (_, id) => `“${chats.nameOf(id)}” was archived.`, undo: (_, id) => chats.setArchived(id, false),
});

const answering = computed(() => chats.isAnswering(props.chat));
type Action = 'cost' | 'rename' | 'archive' | 'clear';
// A tight bar has the room for the name, and the menu says what the chat has cost.
const costInMenu = computed(() => !props.switcher && barIsTight.value);
const actions = computed<MenuItem<Action>[]>(() => [
  ...(costInMenu.value && used.value.answers ? [{ id: 'cost', label: 'Cost', hint: cost(used.value.cost), icon: 'analytics', disabled: true } as const] : []),
  { id: 'rename', label: 'Rename', icon: 'edit' },
  { id: 'archive', label: 'Archive', icon: 'archive', disabled: answering.value, hint: answering.value ? 'Stop the answer first' : undefined },
  { id: 'clear', label: 'Clear', icon: 'trash', danger: true, separated: true, disabled: answering.value || !entries.value.length,
    hint: answering.value ? 'Stop the answer first' : undefined },
]);
async function act(what: Action) {
  const id = props.chat;
  if (what === 'rename') { renaming.value = true; return; }
  if (what === 'archive') { void archiving.run(id); return; }
  if (what !== 'clear') return;
  const sure = await dialog.confirm({
    title: 'Clear chat?', message: `All messages in “${name.value}” will be permanently deleted, and the agent loses their context.`,
    confirmLabel: 'Clear', danger: true,
  });
  if (sure) void clearing.run(id);
}
async function renamed() {
  renaming.value = false;
  await nextTick();
  bar.value?.querySelector('button')?.focus();
}
</script>

<template>
  <div ref="bar" class="title">
    <RenameField v-if="renaming" :name="name" label="Chat name" failed="The chat was not renamed." :rename="(to) => chats.rename(chat, to)" @done="renamed" />
    <AppMenu v-else-if="switcher" :items="others" label="Chats" align="start" button-class="btn quiet title__switch" @select="(id) => emit('choose', id)">
      <span>{{ name }}</span><AppIcon name="chevron-down" :size="12" />
    </AppMenu>
    <h2 v-else class="title__name" :title="name">{{ name }}</h2>
    <template v-if="!isNew(chat)">
      <span class="title__cost" :title="usedLong">{{ used.answers && !costInMenu ? cost(used.cost) : '' }}</span>
      <ProjectOf v-if="movable" class="title__project" :project="chats.find(chat)?.project" :work="{ chats: [chat] }" @moved="chats.list.reload()" />
      <component :is="switcher ? AppMenu : BarMenu" :items="actions" :label="`More for “${name}”`" button-class="icon-btn sm" @select="act" />
    </template>
  </div>
</template>

<style scoped>
.title {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.title__name {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: 400;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.title :deep(.title__switch) {
  min-width: 0;
}
.title :deep(.title__switch) > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.title :deep(.title__project) {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-2);
}
.title__cost {
  flex: none;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
