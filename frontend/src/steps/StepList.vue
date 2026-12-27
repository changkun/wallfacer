<script setup lang="ts">
// What an agent did, step by step: what it said between the steps, the tools
// it used and what went wrong. A step with more to it opens.
import { within, type Inside } from '../lib/paths';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import MarkdownText from '../ui/MarkdownText.vue';
import type { ActivityKind, ActivityRow } from './events';

const props = defineProps<{
  rows: ActivityRow[];
  /** The folders the agent works in. A file in one of them is named from there on. */
  folders: string[];
  /** Whether a press on such a file opens it. */
  opens?: boolean;
  /** How many steps come before these and are not shown, so that an open step stays open when one more is left out. */
  before?: number;
}>();
const emit = defineEmits<{ open: [file: Inside] }>();

const ICON: Record<ActivityKind, IconName> = {
  tool: 'terminal', tool_result: 'alert', thinking: 'think', system: 'alert', text: 'chat', turn: 'user',
};
const isProblem = (row: ActivityRow) => row.label === 'error';
const file = (row: ActivityRow) => (row.path ? within(row.path, props.folders) : null);
</script>

<template>
  <ol class="steps">
    <li v-for="(row, i) in rows" :key="(before ?? 0) + i" :class="[`is-${row.kind}`, { 'is-problem': isProblem(row) }]">
      <template v-if="row.kind === 'turn'">{{ row.label }}</template>
      <template v-else-if="row.kind === 'text'"><AppIcon :name="ICON.text" :size="13" /><MarkdownText class="steps__said" :text="row.summary ?? ''" /></template>
      <component :is="row.detail ? 'details' : 'div'" v-else class="steps__step" :open="row.detail && row.defaultOpen ? true : undefined">
        <component :is="row.detail ? 'summary' : 'div'" class="steps__line">
          <AppIcon :name="ICON[row.kind]" :size="13" />
          <span class="steps__label">{{ isProblem(row) ? 'Problem' : row.label }}</span>
          <button v-if="opens && file(row)" type="button" class="steps__what steps__file" :title="`Open ${row.path}`" @click.stop.prevent="emit('open', file(row)!)">{{ file(row)!.label }}</button>
          <template v-else>
            <span class="steps__what" :title="row.path || row.summary">{{ file(row)?.label ?? row.summary }}</span>
            <code v-if="row.preview && !row.path" :title="row.preview">{{ row.preview }}</code>
          </template>
          <AppIcon v-if="row.detail" class="steps__more" name="chevron-right" :size="12" />
        </component>
        <pre v-if="row.detail">{{ row.detail }}</pre>
      </component>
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
  gap: 8px;
  padding: 3px 0;
}
.steps > li > svg,
.steps__line > svg {
  flex: none;
  margin-top: 3px;
  color: var(--ink-4);
}
.steps > .is-turn {
  align-items: center;
  gap: 10px;
  padding: 12px 0 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.steps > .is-turn::after {
  content: "";
  flex: 1;
  border-top: 1px solid var(--rule);
}
.steps__said {
  flex: 1;
  line-height: 1.5;
  color: var(--ink-2);
}
.steps__step {
  flex: 1;
  min-width: 0;
}
.steps__line {
  display: flex;
  gap: 8px;
  line-height: 1.55;
  list-style: none;
}
.steps__line::-webkit-details-marker {
  display: none;
}
summary.steps__line {
  cursor: pointer;
}
summary.steps__line:hover .steps__what {
  color: var(--ink);
}
.steps__label {
  flex: none;
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.steps__what,
.steps__line > code {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.steps__what {
  flex: 0 1 auto;
}
.steps__file {
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.steps__file:hover {
  color: var(--ink);
  text-decoration: underline;
}
.steps__line > code {
  flex: 1 1 0;
  font: 11px / 1.8 var(--font-mono);
  color: var(--ink-3);
}
.steps__line > .steps__more {
  margin-left: auto;
  transition: rotate var(--dur-hover);
}
[open] > .steps__line > .steps__more {
  rotate: 90deg;
}
.is-problem .steps__label,
.is-problem svg {
  color: var(--err-ink);
}
.steps__step > pre {
  max-height: 320px;
  margin: 4px 0 6px;
  padding: 8px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font: 11.5px / 1.55 var(--font-mono);
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
