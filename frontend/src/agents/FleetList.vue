<script setup lang="ts">
// The fleets, to choose the one that is shown.
import type { Flow } from '../api/types';
import { plural } from '../lib/format';

defineProps<{ fleets: Flow[]; shown?: string }>();
const emit = defineEmits<{ choose: [slug: string] }>();
</script>

<template>
  <section class="card fleets" aria-labelledby="fleets-title">
    <h2 id="fleets-title">Fleets</h2>
    <ul>
      <li v-for="fleet in fleets" :key="fleet.slug">
        <button type="button" :aria-current="fleet.slug === shown || undefined" @click="emit('choose', fleet.slug)">
          <span class="fleets__name" :title="fleet.name">{{ fleet.name || fleet.slug }}</span>
          <span class="fleets__about">{{ fleet.builtin ? 'Built in' : plural(fleet.steps?.length ?? 0, 'agent') }}</span>
        </button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.fleets > h2 {
  margin: 0;
  padding: 12px 14px 6px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.fleets > ul {
  max-height: 240px;
  margin: 0;
  padding: 0 6px 6px;
  overflow-y: auto;
  list-style: none;
}
.fleets button {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 32px;
  padding: 5px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.fleets button:hover {
  background: var(--bg-hover);
}
.fleets button[aria-current] {
  background: var(--bg-active);
}
.fleets__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fleets__about {
  font-size: var(--fs-sm);
  font-weight: 400;
  color: var(--ink-3);
}
.fleets button[aria-current] > .fleets__about {
  color: var(--ink-2);
}
</style>
