<script setup lang="ts">
// What an agent did: its words, and between them its steps, which take little room.
import AgentText from '../files/AgentText.vue';
import type { Inside } from '../lib/paths';
import AppIcon from '../ui/AppIcon.vue';
import FileList from '../ui/FileList.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import type { Line } from './lines';
import StepChain from './StepChain.vue';
import StepRow from './StepRow.vue';

defineProps<{
  lines: Line[];
  /** The folders the agent works in. A file in one of them is named from there on. */
  folders: string[];
  /** Whether a press on such a file opens it. A page of the workspace can always be opened. */
  opens?: boolean;
}>();
const emit = defineEmits<{ open: [file: Inside] }>();
</script>

<template>
  <ol class="steps">
    <li v-for="{ at, rows } in lines" :key="at" :class="`is-${rows.length > 1 ? 'chain' : rows[0].kind}`">
      <StepChain v-if="rows.length > 1" :rows="rows" :folders="folders" :opens="opens" @open="emit('open', $event)" />
      <template v-else-if="rows[0].kind === 'turn'">{{ rows[0].label }}</template>
      <template v-else-if="rows[0].kind === 'message'">
        <MarkdownText v-if="rows[0].summary" typed class="steps__message" :text="rows[0].summary" />
        <FileList class="steps__files" label="Attachments" :files="rows[0].files ?? []" />
      </template>
      <AgentText v-else-if="rows[0].kind === 'text'" class="steps__said" :text="rows[0].summary ?? ''" :folders="opens ? folders : undefined" />
      <template v-else-if="rows[0].kind === 'problem'"><AppIcon name="alert" :size="14" /><span>{{ rows[0].error }}</span></template>
      <StepRow v-else :row="rows[0]" :folders="folders" :opens="opens" @open="emit('open', $event)" />
    </li>
  </ol>
</template>

<style scoped>
.steps {
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-base);
}
.steps > li {
  display: flex;
}
.steps > .is-turn {
  align-items: center;
  gap: 10px;
  padding: 14px 6px 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.steps > .is-turn::after {
  content: "";
  flex: 1;
  border-top: 1px solid var(--rule);
}
/* As in a chat. */
.steps > .is-message {
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  padding: 18px 6px 10px;
}
.steps__message {
  max-width: 85%;
  padding: 8px 14px;
  border-radius: var(--r-xl);
  background: var(--bg-active);
  font-size: var(--fs-md);
  line-height: 1.5;
}
.steps__files {
  justify-content: flex-end;
}
.steps__said {
  flex: 1;
  min-width: 0;
  padding: 10px 6px;
  font-size: var(--fs-md);
  line-height: 1.6;
  color: var(--ink);
}
.steps > li:first-child > .steps__said {
  padding-top: 2px;
}
.steps > .is-problem {
  gap: 10px;
  margin: 6px 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--tint-red);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.is-problem > svg {
  flex: none;
  margin-top: 3px;
  color: var(--err-ink);
}
</style>
