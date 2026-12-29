<script setup lang="ts">
// An agent in the list of a workflow, as a row. A press opens its settings in the row, or its
// page where the workflow cannot be changed.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Agent } from '../api/types';
import { agentLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { markOf } from './marks';
import type { AgentState } from './run';
import { agentOf, type Step } from './workflow';

const props = withDefaults(defineProps<{
  step: Step;
  /** Its definition, if there still is one. */
  agent?: Agent;
  /** Whether its settings are shown. Without it, they cannot be changed. */
  open?: boolean | undefined;
  /** Others are beside it, so there is room for its name only. */
  shares?: boolean;
  /** How it did in the run that is shown. */
  state?: AgentState;
}>(), { agent: undefined, open: undefined, state: undefined });
const emit = defineEmits<{ toggle: [] }>();

const fixed = computed(() => props.open === undefined);
const control = computed(() => (fixed.value ? { is: RouterLink, to: agentLink(props.step.agent) } : { is: 'button', type: 'button', 'aria-expanded': props.open }));
/** What there is to say of it in grey. */
const about = computed(() => (props.state ? [props.state.label, props.state.numbers].filter(Boolean).join(' · ') : props.step.optional ? 'Optional' : ''));
</script>

<template>
  <component v-bind="control" :is="control.is" class="step-row" @click="!fixed && emit('toggle')">
    <MarkTile v-bind="markOf(agent, agentOf(step))" :size="24" />
    <span class="step-row__words" :class="{ 'step-row__words--shares': shares }">
      <span class="step-row__name">{{ agentOf(step) }}</span>
      <span v-if="!step.name" class="step-row__missing">Agent not found</span>
      <span v-else-if="!shares && agent?.description" class="step-row__about">{{ agent.description }}</span>
    </span>
    <span v-if="about" class="step-row__state"><StateGlyph v-if="state" :glyph="state.glyph" label="" :size="13" /> {{ about }}</span>
    <AppIcon :name="fixed ? 'chevron-right' : open ? 'chevron-up' : 'chevron-down'" class="step-row__way" :size="13" />
  </component>
</template>

<style scoped>
.step-row {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 10px;
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  min-height: max(44px, var(--touch));
  padding: 3px 14px;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}
.step-row:hover {
  background: var(--bg-hover);
}
.step-row__words {
  flex: 1;
  display: flex;
  align-items: baseline;
  gap: 1px 12px;
  min-width: 0;
}
.step-row__name,
.step-row__about {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.step-row__name {
  flex: none;
  max-width: 100%;
  font-weight: var(--fw-medium);
}
.step-row__about,
.step-row__state {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.step-row__missing {
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
.step-row__state {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: none;
}
.step-row__way {
  flex: none;
  color: var(--ink-3);
}
/* A name that has half of the width is whole, in two lines if it must. */
.step-row__words--shares {
  flex-wrap: wrap;
}
.step-row__words--shares > .step-row__name {
  overflow-wrap: anywhere;
  white-space: normal;
  line-height: 1.25;
}
@media (max-width: 720px) {
  .step-row__words {
    flex-direction: column;
    align-items: flex-start;
    line-height: 1.3;
  }
  .step-row__about {
    max-width: 100%;
  }
}
</style>
