<script lang="ts">
import type { RouteLocationRaw } from 'vue-router';
import type { ListedFile } from './FileList.vue';

export interface QueuedMessage {
  id: string;
  text: string;
  /** How many comments on files go with it. Where they came from, they can be changed. */
  comments?: number;
  files?: ListedFile[];
  /** A few words on what it is about or whom it is from. */
  note?: string;
  /** The page of whoever sent it, named after the note. */
  link?: { text: string; to: RouteLocationRaw };
  /** Why it was not taken. */
  refused?: string;
  /** Written by the server, so a person does not change it. */
  fixed?: boolean;
}
</script>

<script setup lang="ts">
// The messages to an agent that it has not read yet, above the field for the
// next one. The pencil gives one back to the field; Cancel removes it.
import { RouterLink } from 'vue-router';
import AppIcon from './AppIcon.vue';
import FileList from './FileList.vue';
import MarkdownText from './MarkdownText.vue';

defineProps<{ messages: QueuedMessage[]; why: string; busy: (id: string) => boolean }>();
const emit = defineEmits<{ edit: [id: string]; cancel: [id: string] }>();
</script>

<template>
  <section v-if="messages.length" class="queue" aria-label="Queued messages">
    <header class="queue__head">
      <AppIcon name="pause" :size="12" /> <span role="status">{{ why }}</span>
      <slot name="action" />
    </header>
    <ul>
      <li v-for="item in messages" :key="item.id">
        <div class="queue__text">
          <span v-if="item.note" class="queue__note">{{ item.link ? `${item.note} ` : item.note }}<RouterLink v-if="item.link" class="link" :to="item.link.to">{{ item.link.text }}</RouterLink></span>
          <MarkdownText v-if="item.text" typed :text="item.text" />
          <span v-if="item.comments" class="queue__note">{{ item.text ? tn(item.comments, 'With {0} comment', 'With {0} comments') : tn(item.comments, '{0} comment', '{0} comments') }}</span>
          <span v-if="item.refused" class="queue__refused" role="alert">{{ item.refused }}</span>
          <FileList v-if="item.files" class="queue__files" label="Attachments" :files="item.files" />
        </div>
        <template v-if="!item.fixed">
          <button v-if="item.text || item.files?.length" type="button" class="icon-btn sm" aria-label="Edit message" title="Edit" :disabled="busy(item.id)" @click="emit('edit', item.id)"><AppIcon name="edit" :size="13" /></button>
          <button type="button" class="btn quiet" aria-label="Remove message" :disabled="busy(item.id)" @click="emit('cancel', item.id)">Remove</button>
        </template>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.queue {
  max-height: 180px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border: 1px solid var(--rule);
  border-radius: var(--r-float);
  background: var(--tint-neutral);
  font-size: var(--fs-base);
}
.queue__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 26px;
  padding: 6px 8px 2px 12px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.queue__head > :deep(.btn) {
  margin-left: auto;
}
.queue ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.queue li {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px 6px 12px;
}
.queue__text {
  flex: 1;
  min-width: 0;
}
.queue__text > .markdown-text {
  max-height: 4.5em;
  overflow: hidden;
  font-size: inherit;
  line-height: 1.5;
}
.queue__note,
.queue__refused {
  display: block;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.queue__refused {
  color: var(--err-ink);
}
.queue__files {
  padding: 2px 0;
}
</style>
