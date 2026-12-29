<script setup lang="ts">
// The agents of a workflow in one line of a list, each by its mark and its name.
import { computed } from 'vue';
import type { Agent, Flow } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import { markOf } from './marks';
import { agentOf, coordinationOf, legsOf, stagesOf } from './workflow';

const props = defineProps<{ flow: Flow; agents: ReadonlyMap<string, Agent> }>();
const legs = computed(() => legsOf(stagesOf(props.flow.steps), coordinationOf(props.flow)));
</script>

<template>
  <span>
    <template v-for="(leg, i) in legs" :key="leg.steps[0].agent">
      <AppIcon v-if="i" class="relay-line__arrow" name="forward" :size="11" aria-hidden="true" />
      <template v-for="(s, j) in leg.steps" :key="s.agent">
        <template v-if="j">, </template><MarkTile v-bind="markOf(agents.get(s.agent), agentOf(s))" class="relay-line__mark" :size="16" />{{ agentOf(s) }}
      </template>
    </template>
  </span>
</template>

<style scoped>
.relay-line__arrow {
  display: inline-block;
  margin: 0 5px;
  vertical-align: -1px;
  color: var(--ink-4);
}
.relay-line__mark {
  margin-right: 5px;
  vertical-align: -3px;
}
</style>
