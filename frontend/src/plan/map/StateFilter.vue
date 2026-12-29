<script setup lang="ts">
// What the marks and lines of the graph mean, and which states are shown.
import { computed } from 'vue';
import AppIcon from '../../ui/AppIcon.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { drawnIn, statesIn } from './graph';

const props = defineProps<{
  states: ReturnType<typeof statesIn>;
  hidden: ReadonlySet<string>;
  /** What the graph has now. The key names nothing else. */
  drawn: ReturnType<typeof drawnIn>;
}>();
/** Whether what is archived is in the graph, whatever its state is. */
const archived = defineModel<boolean>('archived', { required: true });
const own = computed(() => props.states.filter((s) => s.status !== 'archived'));
const emit = defineEmits<{ toggle: [status: string] }>();
</script>

<template>
  <section class="card key">
    <h2>Show</h2>
    <div class="key__states">
      <label v-for="s in own" :key="s.status" class="key__state">
        <input type="checkbox" :checked="!hidden.has(s.status)" @change="emit('toggle', s.status)">
        <StateGlyph :glyph="s.glyph" :share="s.share" label="" :size="14" /> {{ s.label }} <span class="key__quiet">{{ s.nodes }}</span>
      </label>
      <label class="key__state"><input v-model="archived" type="checkbox"><AppIcon name="archive" :size="14" /> Archived</label>
    </div>
    <ul v-if="Object.values(drawn).includes(true)" class="key__signs">
      <li v-if="drawn.spec"><svg aria-hidden="true"><rect x="8" y="2" width="10" height="10" rx="2" /></svg> spec</li>
      <li v-if="drawn.task"><svg aria-hidden="true"><circle cx="13" cy="7" r="5" /></svg> task</li>
      <li v-if="drawn.archived"><svg aria-hidden="true"><g class="key__archived"><rect x="2" y="2.5" width="9" height="9" rx="2" /><circle cx="19" cy="7" r="4.5" /></g></svg> archived</li>
      <li v-if="drawn.blocks"><svg aria-hidden="true"><path d="M1 7h24" /></svg> blocks</li>
      <li v-if="drawn.contains"><svg aria-hidden="true"><path d="M1 7h24" stroke-dasharray="2 3" /></svg> contains</li>
      <li v-if="drawn.dispatched"><svg aria-hidden="true"><path class="key__dispatch" d="M1 7h24" /></svg> dispatched as</li>
      <li v-if="drawn.critical"><svg aria-hidden="true"><path class="key__chain" d="M1 7h24" /></svg> critical path</li>
    </ul>
  </section>
</template>

<style scoped>
.key {
  padding: 10px 14px 12px;
  font-size: var(--fs-sm);
}
.key > h2 {
  margin: 0 0 6px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.key__states,
.key__signs {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(118px, 1fr));
  gap: 4px 10px;
}
.key__state {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(22px, var(--touch));
  cursor: pointer;
}
.key__state > input {
  margin: 0;
}
.key__quiet {
  color: var(--ink-3);
}
.key__signs {
  margin: 10px 0 0;
  padding: 10px 0 0;
  border-top: 1px solid var(--rule);
  color: var(--ink-3);
  list-style: none;
}
.key__signs > li {
  display: flex;
  align-items: center;
  gap: 6px;
}
.key__signs svg {
  flex: none;
  width: 26px;
  height: 14px;
  fill: var(--ink-3);
  stroke: var(--ink-3);
  stroke-width: 1.5;
}
.key__signs .key__archived {
  fill: none;
}
.key__signs .key__dispatch {
  stroke: var(--run);
}
.key__signs .key__chain {
  stroke: var(--accent);
  stroke-width: 2;
}
@media (max-width: 860px) {
  .key__states {
    row-gap: 0;
  }
}
</style>
