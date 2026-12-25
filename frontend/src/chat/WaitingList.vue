<script setup lang="ts">
// The messages of a chat that wait, because the agent answers one at a time.
import { computed } from 'vue';
import type { WaitingChatMessage } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useAbout, useSpecNames } from './about';
import { useChatStore } from './chats';

const props = defineProps<{ chat: string }>();
/** A message is back in the field, to be changed. */
const emit = defineEmits<{ edit: [] }>();
const chats = useChatStore();
const { nameOf } = useSpecNames();
const about = useAbout(() => props.chat);

const waiting = computed(() => chats.waiting(props.chat));
const why = computed(() => {
  if (waiting.value[0]?.refused) return 'Not sent.';
  if (chats.busy === props.chat) return 'Sent when this answer is complete.';
  if (chats.busy) return `Waiting for “${chats.nameOf(chats.busy)}” to finish.`;
  return 'Sent when the agent is free.';
});

const taking = useAction(async (item: WaitingChatMessage, edit: boolean) => {
  await chats.takeBack(props.chat, item, edit);
  if (!edit) return;
  about.choose(item.focused_spec ?? '');
  emit('edit');
}, { failed: 'The message was not taken back.', key: ({ id }) => id });
</script>

<template>
  <section v-if="waiting.length" class="waiting" aria-label="Messages that wait">
    <header class="waiting__head"><AppIcon name="pause" :size="12" /> <span role="status">{{ why }}</span></header>
    <ul>
      <li v-for="item in waiting" :key="item.id">
        <div class="waiting__text">
          <MarkdownText typed :text="item.text" />
          <span v-if="item.focused_spec" class="waiting__about">About “{{ nameOf(item.focused_spec) }}”</span>
          <span v-if="item.refused" class="waiting__refused" role="alert">{{ item.refused }}</span>
        </div>
        <button type="button" class="icon-btn sm" aria-label="Edit the message" title="Back into the field, to change it" :disabled="taking.busy(item.id)" @click="taking.run(item, true)"><AppIcon name="edit" :size="13" /></button>
        <button type="button" class="btn quiet" :disabled="taking.busy(item.id)" @click="taking.run(item, false)">Cancel</button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.waiting {
  max-height: 180px;
  overflow-y: auto;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
  font-size: var(--fs-base);
}
.waiting__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 26px;
  padding: 6px 12px 2px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.waiting ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.waiting li {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px 6px 12px;
}
.waiting__text {
  flex: 1;
  min-width: 0;
  max-height: 4.5em;
  overflow: hidden;
}
.waiting__text > .markdown-text {
  font-size: inherit;
  line-height: 1.5;
}
.waiting__about,
.waiting__refused {
  display: block;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.waiting__refused {
  color: var(--err-ink);
}
</style>
