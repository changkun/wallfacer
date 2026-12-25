<script setup lang="ts">
// The messages of a chat that wait, because the agent answers one at a time.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useAction } from '../ui/action';
import { useSpecNames } from './about';
import { useChatStore } from './chats';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { fileSource } from './mentions';

const props = defineProps<{ chat: string }>();
const chats = useChatStore();
const { nameOf } = useSpecNames();

const waiting = computed(() => chats.kept(props.chat).waiting);
const why = computed(() => {
  if (chats.busy === props.chat) return 'Sent when this answer is complete.';
  if (chats.busy) return `Waiting for “${chats.nameOf(chats.busy)}” to finish.`;
  return 'Not sent yet.';
});
const sending = useAction(() => chats.sendWaiting(props.chat), { failed: 'The message was not sent.' });

const editing = ref('');
const text = ref('');
const field = ref<InstanceType<typeof MarkdownField>[]>([]);
watch(editing, chats.holdWaiting, { flush: 'sync' });
watch(() => props.chat, () => { editing.value = ''; });
onBeforeUnmount(() => { editing.value = ''; });
function edit(id: string, from: string) {
  editing.value = id;
  text.value = from;
  void nextTick(() => field.value[0]?.focus());
}
function save() {
  if (text.value.trim()) chats.changeWaiting(props.chat, editing.value, { text: text.value.trim(), refused: undefined });
  editing.value = '';
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); save(); }
  if (e.key === 'Escape') { e.preventDefault(); editing.value = ''; }
}

function cancel(id: string, from: string) {
  chats.dropWaiting(props.chat, id);
  // The first message of a chat goes back into the field, or the chat would be left with nothing.
  const { history } = chats.talk(props.chat);
  if (!history.data.value?.length && !waiting.value.length && !chats.kept(props.chat).text) chats.keep(props.chat, { text: from });
}
</script>

<template>
  <section v-if="waiting.length" class="waiting" aria-label="Messages that wait">
    <header class="waiting__head">
      <AppIcon name="pause" :size="12" /> <span role="status">{{ why }}</span>
      <button v-if="!chats.busy" type="button" class="btn quiet" :disabled="sending.busy() || !!editing" @click="sending.run()">Send now</button>
    </header>
    <ul>
      <li v-for="item in waiting" :key="item.id">
        <MarkdownField v-if="editing === item.id" ref="field" v-model="text" class="waiting__edit" label="The message that waits" :rows="1" small :sources="[fileSource]" @keydown="onKey">
          <button type="button" class="btn quiet waiting__discard" @click="editing = ''">Discard</button>
          <button type="button" class="btn sm" @click="save">Save</button>
        </MarkdownField>
        <template v-else>
          <div class="waiting__text">
            <MarkdownText typed :text="item.text" />
            <span v-if="item.spec" class="waiting__about">About “{{ nameOf(item.spec) }}”</span>
            <span v-if="item.refused" class="waiting__refused" role="alert">{{ item.refused }}</span>
          </div>
          <button type="button" class="icon-btn sm" aria-label="Edit the message" title="Edit the message" @click="edit(item.id, item.text)"><AppIcon name="edit" :size="13" /></button>
          <button type="button" class="btn quiet" @click="cancel(item.id, item.text)">Cancel</button>
        </template>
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
.waiting__head > .btn {
  margin-left: auto;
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
/* As high as the list, which scrolls. */
.waiting__edit {
  --md-max: 90px;
  flex: 1;
  min-width: 0;
}
.waiting__discard {
  margin-left: auto;
}
</style>
