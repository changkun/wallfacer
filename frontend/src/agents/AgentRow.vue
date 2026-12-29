<script setup lang="ts">
// An agent of the person's own among others: what it does, that it may not change files, which
// model it always has, and how its last runs ended.
import { computed } from 'vue';
import type { Agent } from '../api/types';
import type { Glyph } from '../lib/labels';
import { agentLink } from '../lib/links';
import { chosenModel, logoOf, modelName } from '../models/models';
import { useConfigStore } from '../stores/config';
import LogoMark from '../ui/LogoMark.vue';
import MarkTile from '../ui/MarkTile.vue';
import RunStrip from '../ui/RunStrip.vue';
import { filesOf } from './agentForm';
import { markOf } from './marks';

const props = defineProps<{ agent: Agent; runs: Glyph[] }>();
const config = useConfigStore();
const name = computed(() => props.agent.title || props.agent.slug);
const model = computed(() => chosenModel(config.server, props.agent));
/** Most can change files, so only the others have a word. */
const FILES = { change: '', read: 'Read-only', none: 'No files' };
const files = computed(() => FILES[filesOf(props.agent)]);
</script>

<template>
  <li class="row agent-row">
    <MarkTile v-bind="markOf(agent, name)" :size="28" />
    <span class="agent-row__words">
      <RouterLink class="agent-row__name" :to="agentLink(agent.slug)">{{ name }}</RouterLink>
      <span v-if="agent.description" class="agent-row__about">{{ agent.description }}</span>
    </span>
    <span class="row-end agent-row__end">
      <RunStrip v-if="runs.length" :runs="runs" />
      <LogoMark v-if="model" :name="logoOf(config.server, model)" :label="modelName(config.server, model)" :size="15" />
      <span v-if="files">{{ files }}</span>
    </span>
  </li>
</template>

<style scoped>
.agent-row {
  position: relative;
  padding: 10px 14px;
}
.agent-row:hover {
  background: var(--bg-hover);
}
.agent-row:first-child {
  border-radius: var(--r-lg) var(--r-lg) 0 0;
}
.agent-row:last-child {
  border-radius: 0 0 var(--r-lg) var(--r-lg);
}
.agent-row:only-child {
  border-radius: var(--r-lg);
}
.agent-row__words {
  display: flex;
  flex: 1;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.agent-row__name,
.agent-row__about {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-row__name {
  flex: none;
  max-width: 100%;
  color: inherit;
  font-size: var(--fs-base);
  text-decoration: none;
}
/* The link covers the row, so it is pressed anywhere. */
.agent-row__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
}
.agent-row__name:focus-visible {
  outline: none;
}
.agent-row:has(.agent-row__name:focus-visible) {
  outline: 2px solid var(--ink-3);
  outline-offset: -2px;
}
.agent-row__about,
.agent-row__end {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.agent-row__end {
  position: relative; /* above the link, for its tooltips */
  gap: 12px;
  pointer-events: none;
}
.agent-row__end > * {
  pointer-events: auto;
}
@media (max-width: 560px) {
  .agent-row__words {
    flex-direction: column;
    align-items: stretch;
    gap: 1px;
  }
}
</style>
