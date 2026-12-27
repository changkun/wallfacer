<script setup lang="ts">
// The messages of a chat that wait, because the agent answers one at a time.
import { computed } from 'vue';
import { filesOf } from '../attachments/files';
import { useAction } from '../ui/action';
import MessageQueue, { type QueuedMessage } from '../ui/MessageQueue.vue';
import { useAbout, useSpecNames } from './about';
import { useChatStore } from './chats';
import { useCommands } from './commands';
import { chatFiles } from './talks';

const props = defineProps<{ chat: string }>();
/** A message is back in the field, to be changed. */
const emit = defineEmits<{ edit: [] }>();
const chats = useChatStore();
const commands = useCommands();
const { nameOf } = useSpecNames();
const about = useAbout(() => props.chat);

const waiting = computed(() => chats.waiting(props.chat));
const messages = computed<QueuedMessage[]>(() => waiting.value.map(({ id, text, files, comments, focused_spec, refused }) => (
  { id, text: commands.said(text), comments: comments?.length, files: filesOf(chatFiles(props.chat), files), refused, note: focused_spec && `About “${nameOf(focused_spec)}”` })));
const why = computed(() => {
  if (waiting.value[0]?.refused) return 'Not sent.';
  if (chats.busy === props.chat) return 'Sent when this answer is complete.';
  if (chats.busy) return `Waiting for “${chats.nameOf(chats.busy)}” to finish.`;
  return 'Sent when the agent is free.';
});

const taking = useAction(async (id: string, edit: boolean) => {
  const item = waiting.value.find((m) => m.id === id);
  if (!item) return;
  await chats.takeBack(props.chat, item, edit);
  if (!edit) return;
  about.choose(item.focused_spec ?? '');
  emit('edit');
}, { failed: 'The message was not taken back.', key: (id) => id });
</script>

<template>
  <MessageQueue :messages="messages" :why="why" :busy="taking.busy" @edit="taking.run($event, true)" @cancel="taking.run($event, false)" />
</template>
