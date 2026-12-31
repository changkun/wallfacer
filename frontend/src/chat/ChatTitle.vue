<script setup lang="ts">
// The name of a chat, which is also the way to the others, and what can be done with it.
import { computed, nextTick, ref, watch } from 'vue';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import RenameField from '../ui/RenameField.vue';
import { useChatActions, useChatCost, type ChatAction } from './chatActions';
import { newestFirst } from './chatList';
import { useChatStore } from './chats';
import { isNew, NEW } from './talks';

const props = defineProps<{ chat: string }>();
const emit = defineEmits<{ choose: [chat: string] }>();

const chats = useChatStore();
const name = computed(() => chats.nameOf(props.chat));

const others = computed<MenuItem[]>(() => [
  { id: NEW, label: t('New'), icon: 'add' },
  ...newestFirst(chats.shown).map((c, i) => ({
    id: c.id, label: chats.nameOf(c.id), checked: c.id === props.chat, separated: i === 0,
    hint: chats.isAnswering(c.id) ? t('Answering') : chats.known(c.id)?.unread ? t('Unread') : undefined,
  })),
]);

const renaming = ref(false);
const bar = ref<HTMLElement | null>(null);
watch(() => props.chat, () => { renaming.value = false; });

const spent = useChatCost(() => props.chat);
const { items, act } = useChatActions();
function chosen(what: ChatAction) {
  if (what === 'rename') renaming.value = true;
  else void act(props.chat, what);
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
    <AppMenu v-else :items="others" label="Chats" align="start" button-class="btn quiet title__switch" @select="(id) => emit('choose', id)">
      <span>{{ name }}</span><AppIcon name="chevron-down" :size="12" />
    </AppMenu>
    <template v-if="!isNew(chat)">
      <span class="title__cost" :title="spent.title.value">{{ spent.text.value }}</span>
      <AppMenu :items="items(chat)" :label="t('More for “{0}”', name)" button-class="icon-btn sm" @select="chosen" />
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
.title :deep(.title__switch) {
  flex: 0 1 auto;
  min-width: 0;
}
.title :deep(.title__switch) > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
