<script setup lang="ts">
// Something that has happened to the task: a quiet line with its time. What a person wrote to the
// agent, the text of the task first, stands there as in a chat, and any other text is one press away.
import { RouterLink } from 'vue-router';
import { filesOf } from '../../attachments/files';
import { dateTime } from '../../lib/format';
import { taskLink } from '../../lib/links';
import { TASK_STATUS } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import FileList from '../../ui/FileList.vue';
import LongText from '../../ui/LongText.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { Entry } from './events';

defineProps<{ of: string; entry: Entry; time: string }>();
const now = useNow();

/** The states that stay are drawn, and those that something goes through are not. */
const glyphOf = ({ state }: Entry) => (state && ['waiting', 'done', 'failed', 'cancelled'].includes(state) ? TASK_STATUS[state].glyph : undefined);
</script>

<template>
  <div v-if="entry.person" class="message" :title="dateTime(entry.at, now)">
    <LongText v-if="entry.body" class="message__text"><MarkdownText typed :text="entry.body" /></LongText>
    <FileList v-if="entry.files" class="message__files" label="Attachments" :files="filesOf(`/tasks/${of}`, entry.files)" />
  </div>
  <component :is="entry.body ? 'details' : 'div'" v-else class="happened" :data-tone="entry.tone" :open="entry.tone === 'err' || undefined">
    <component :is="entry.body ? 'summary' : 'div'" class="happened__line">
      <StateGlyph v-if="!entry.body && glyphOf(entry)" :glyph="glyphOf(entry)!" label="" :size="14" />
      <span class="happened__what">{{ entry.task ? `${entry.text} ` : entry.text }}<RouterLink v-if="entry.task" class="link" :to="taskLink(entry.task.id)">{{ entry.task.name }}</RouterLink></span>
      <AppIcon v-if="entry.body" class="happened__opens" name="chevron-right" :size="12" />
      <time :datetime="entry.at" :title="dateTime(entry.at, now)">{{ time }}</time>
    </component>
    <pre v-if="entry.printed" class="happened__text happened__printed">{{ entry.body }}</pre>
    <MarkdownText v-else-if="entry.body" class="happened__text" :text="entry.body" />
    <FileList v-if="entry.files" class="happened__text" label="Attachments" :files="filesOf(`/tasks/${of}`, entry.files)" />
  </component>
</template>

<style scoped>
.message {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  padding: 14px 0 10px;
}
.message__text {
  max-width: 85%;
  padding: 8px 14px;
  border-radius: var(--r-xl);
  background: var(--bg-active);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.message__files {
  justify-content: flex-end;
}
.happened__line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 5px 8px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
  list-style: none;
}
.happened__line::-webkit-details-marker {
  display: none;
}
summary.happened__line {
  cursor: pointer;
}
summary.happened__line:hover {
  background: var(--bg-hover);
}
.happened[open] > summary > .happened__opens {
  rotate: 90deg;
}
.happened__opens {
  flex: none;
  color: var(--ink-4);
}
.happened__what {
  min-width: 0;
}
.happened[data-tone="err"] .happened__what {
  color: var(--err-ink);
}
.happened time {
  flex: none;
  margin-left: auto;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.happened__text {
  padding: 2px 0 10px;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
.happened__printed {
  max-height: 200px;
  margin: 0;
  overflow-y: auto;
  font: var(--fs-xs) / 1.55 var(--font-mono);
  letter-spacing: 0;
  white-space: pre-wrap;
}
</style>
