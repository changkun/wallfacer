<script setup lang="ts">
// What the marks and lines of the graph mean, and which states are shown.
import type { statesIn } from './graph';

defineProps<{ states: ReturnType<typeof statesIn>; hidden: ReadonlySet<string>; archive: boolean }>();
const emit = defineEmits<{ toggle: [status: string] }>();
</script>

<template>
  <section class="card key">
    <h2>Shown</h2>
    <div class="key__states">
      <label v-for="s in states" :key="s.status" class="key__state">
        <input type="checkbox" :checked="!hidden.has(s.status)" @change="emit('toggle', s.status)">
        <span class="key__dot" :style="{ background: s.color }" /> {{ s.label }} <span class="key__quiet">{{ s.nodes }}</span>
      </label>
    </div>
    <ul class="key__signs">
      <li><svg aria-hidden="true"><rect x="8" y="2" width="10" height="10" rx="2" /></svg> a spec</li>
      <li><svg aria-hidden="true"><circle cx="13" cy="7" r="5" /></svg> a task</li>
      <li v-if="archive"><svg aria-hidden="true"><g class="key__archived"><rect x="2" y="2.5" width="9" height="9" rx="2" /><circle cx="19" cy="7" r="4.5" /></g></svg> archived</li>
      <li><svg aria-hidden="true"><path d="M1 7h24" /></svg> comes before</li>
      <li><svg aria-hidden="true"><path d="M1 7h24" stroke-dasharray="2 3" /></svg> contains</li>
      <li><svg aria-hidden="true"><path class="key__dispatch" d="M1 7h24" /></svg> became a task</li>
      <li><svg aria-hidden="true"><path class="key__chain" d="M1 7h24" /></svg> critical path</li>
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
  min-height: 22px;
  cursor: pointer;
}
.key__state > input {
  margin: 0;
  accent-color: var(--accent);
}
.key__dot {
  flex: none;
  width: 9px;
  height: 9px;
  border-radius: 50%;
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
</style>
