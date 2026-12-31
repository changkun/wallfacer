<script setup lang="ts">
// An agent in the list of a workflow, as a row. A press opens in it what there is to set.
import { computed } from 'vue';
import type { Agent } from '../api/types';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { markOf } from './marks';
import type { AgentState } from './run';
import { agentOf, type Step } from './workflow';

const props = defineProps<{
  step: Step;
  /** Its definition, if there still is one. */
  agent?: Agent;
  /** Whether its settings are shown. */
  open: boolean;
  /** Others are beside it, so there is room for its name only. */
  shares?: boolean;
  /** How it did in the run that is shown. */
  state?: AgentState;
}>();
const emit = defineEmits<{ toggle: [] }>();

/** What there is to say of it in grey. */
const about = computed(() => (props.state ? [props.state.label, props.state.numbers].filter(Boolean).join(' · ') : props.step.optional ? t('Optional', { as: 'step' }) : ''));
</script>

<template>
  <button type="button" class="step-row" :aria-expanded="open" @click="emit('toggle')">
    <MarkTile v-bind="markOf(agent, agentOf(step))" :size="24" />
    <span class="step-row__words">
      <span class="step-row__name">{{ agentOf(step) }}</span>
      <span v-if="!step.name" class="step-row__missing">Not found</span>
      <span v-else-if="!shares && agent?.description" class="step-row__about">{{ agent.description }}</span>
    </span>
    <span v-if="about" class="step-row__state"><StateGlyph v-if="state" :glyph="state.glyph" label="" :size="13" /> {{ about }}</span>
    <AppIcon :name="open ? 'chevron-up' : 'chevron-down'" class="step-row__way" :size="13" />
  </button>
</template>

<style scoped>
.step-row {
  display: flex;
  flex: 1;
  align-items: center;
  gap: var(--gap-inline);
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  min-height: max(36px, var(--touch));
  padding: 3px 14px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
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
}
.step-row__about,
.step-row__state {
  color: var(--ink-3);
}
.step-row__missing {
  color: var(--err-ink);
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
@media (max-width: 720px) {
  .step-row__words {
    flex-direction: column;
    align-items: flex-start;
    line-height: 1.3;
  }
  .step-row__about {
    max-width: 100%;
    font-size: var(--fs-sm);
  }
}
</style>
