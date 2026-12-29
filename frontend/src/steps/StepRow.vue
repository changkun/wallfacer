<script setup lang="ts">
// One step of an agent: a tool it used, or what it thought. One with more to it opens.
import { computed, ref } from 'vue';
import { elapsed, plural, tokens } from '../lib/format';
import { within, type Inside } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import type { ActivityRow } from './events';
import { linesOf } from './lines';
import StepDetail from './StepDetail.vue';
import StepList from './StepList.vue';
import { partsOf } from './use';
import { inWords } from './words';

const props = defineProps<{ row: ActivityRow; folders: string[]; opens?: boolean }>();
const emit = defineEmits<{ open: [file: Inside] }>();

const ICON: Record<string, IconName> = {
  Bash: 'terminal', Read: 'file', Write: 'edit', Edit: 'edit', MultiEdit: 'edit', NotebookEdit: 'edit', Glob: 'search', Grep: 'search',
  LS: 'folder', WebFetch: 'external', WebSearch: 'external', Task: 'robot', Agent: 'robot', TodoWrite: 'check',
};
const icon = computed(() => {
  if (props.row.running) return 'spinner';
  if (props.row.error) return 'alert';
  return props.row.kind === 'thinking' ? 'think' : ICON[props.row.label] ?? 'code';
});
const workspace = useOpenWorkspaceStore();
const kept = computed(() => workspace.inApp(props.row.path ?? ''));
const file = computed(() => kept.value ?? (props.row.path ? within(props.row.path, props.folders) : null));
const parts = computed(() => partsOf(props.row));
/** What another agent did that this step has started. */
const helped = computed(() => props.row.within ?? []);
const helps = computed(() => (props.row.running ? helped.value.findLast((r) => r.running) : undefined));
/** A step that took less than a second needs no time. */
const took = computed(() => {
  const { from, to } = props.row;
  return from && to && to - from >= 1000 ? elapsed(from, to, to) : '';
});

/** What is in it is drawn when somebody looks. */
const looked = ref(false);
</script>

<template>
  <component :is="parts.length ? 'details' : 'div'" class="step" :class="{ 'step--failed': row.error }" @toggle="looked ||= ($event.target as HTMLDetailsElement).open">
    <component :is="parts.length ? 'summary' : 'div'" class="step__line">
      <AppIcon :name="icon" :size="14" />
      <span class="step__label">{{ row.label }}</span>
      <button v-if="file && (opens || kept)" type="button" class="step__what step__file" :title="`Open ${row.path}`" @click.stop.prevent="emit('open', file)">{{ file.label }}</button>
      <template v-else>
        <span v-if="file || row.summary" class="step__what" :title="row.path || row.summary">{{ file?.label ?? row.summary }}</span>
        <code v-if="row.preview && !row.path" :title="row.preview">{{ row.preview }}</code>
        <span v-if="helps" class="step__helps">{{ helps.kind === 'tool' ? inWords(helps) : 'Thinking' }}</span>
      </template>
      <span class="step__end">
        <span v-if="row.error" class="step__failed">Failed</span>
        <span v-if="helped.length">{{ plural(helped.length, 'step') }}</span>
        <span v-if="row.tokens">{{ tokens(row.tokens) }} tokens</span>
        <span v-if="took">{{ took }}</span>
        <AppIcon v-if="parts.length" class="step__more" name="chevron-right" :size="12" />
      </span>
    </component>
    <StepDetail v-if="looked" :parts="parts" />
    <StepList v-if="looked && helped.length" class="step__within" :lines="linesOf(helped, { fold: 'several' })" :folders="folders" :opens="opens" @open="emit('open', $event)" />
  </component>
</template>

<style scoped>
.step {
  flex: 1;
  min-width: 0;
}
.step__line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 26px;
  padding: 0 6px;
  border-radius: var(--r-sm);
  list-style: none;
}
.step__line::-webkit-details-marker {
  display: none;
}
summary.step__line {
  min-height: max(26px, var(--touch));
  cursor: pointer;
}
summary.step__line:hover {
  background: var(--bg-hover);
}
.step__line > svg {
  color: var(--ink-3);
}
.step__label {
  flex: none;
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.step__what,
.step__line > code {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.step__what {
  flex: 0 1 auto;
}
.step__helps {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.step__within {
  margin: 0 0 10px 22px;
}
.step__file {
  min-height: var(--touch);
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  text-decoration: underline var(--ink-4);
  text-underline-offset: 3px;
  cursor: pointer;
}
.step__file:hover {
  color: var(--ink);
  text-decoration-color: currentColor;
}
.step__line > code {
  flex: 1 1 0;
  font: 11px / 1.8 var(--font-mono);
  color: var(--ink-3);
}
.step__end {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
  padding-left: 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.step__more {
  color: var(--ink-4);
  transition: rotate var(--dur-hover);
}
[open] > .step__line .step__more {
  rotate: 90deg;
}
.step--failed > .step__line > svg,
.step__failed {
  color: var(--err-ink);
}
</style>
