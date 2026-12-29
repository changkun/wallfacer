<script setup lang="ts">
// A workflow among others: who works in it, what it is for, and how its last runs ended.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import { plural } from '../lib/format';
import type { Glyph } from '../lib/labels';
import { workflowLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import RunStrip from '../ui/RunStrip.vue';
import FlowMarks from './FlowMarks.vue';
import { coordinationOf, stagesOf } from './workflow';

const props = defineProps<{ flow: Flow; agents: ReadonlyMap<string, Agent>; runs: Glyph[]; usual: boolean; busy: boolean }>();
const emit = defineEmits<{ use: [] }>();
const name = computed(() => props.flow.name || props.flow.slug);
</script>

<template>
  <li class="card pick">
    <div class="pick__drawing"><FlowMarks :stages="stagesOf(flow.steps)" :how="coordinationOf(flow)" :agents="agents" /></div>
    <div class="pick__text">
      <h3><RouterLink class="pick__link" :to="workflowLink(flow.slug)">{{ name }}</RouterLink></h3>
      <p v-if="flow.description">{{ flow.description }}</p>
    </div>
    <div class="pick__foot">
      <template v-if="runs.length"><RunStrip :runs="runs" /><span>{{ plural(runs.length, 'run') }}</span></template>
      <span v-if="usual" class="pick__usual" title="Used for new tasks"><AppIcon name="check" :size="13" /> Default</span>
      <button v-else type="button" class="btn ghost pick__use" :aria-label="`Use “${name}”`" title="Use for new tasks" :disabled="busy" @click="emit('use')">Use</button>
    </div>
  </li>
</template>

<style scoped>
.pick__drawing {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 124px;
  padding: 0 24px;
  border-bottom: 1px solid var(--rule);
  border-radius: var(--r-lg) var(--r-lg) 0 0;
  background: var(--tint-neutral);
}
.pick__usual {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-left: auto;
  color: var(--ink-2);
}
.pick__usual > svg {
  color: var(--ok);
}
.pick__use {
  position: relative; /* above the link of the card */
  margin-left: auto;
}
</style>
