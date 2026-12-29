<script setup lang="ts">
// The first time, in the place where the page later has its number: what was found in the
// repository, and the way to a release that follows from it.
import type { Offer } from './choices';
import ShipFlow from './ShipFlow.vue';

defineProps<{ offer: Offer; text: string; busy: boolean }>();
defineEmits<{ take: []; change: []; aside: [] }>();
</script>

<template>
  <section class="first" aria-label="Suggestion">
    <h1>{{ text }}</h1>
    <ShipFlow :shipping="offer.shipping" :check="offer.check" of="the workspace" fixed />
    <div class="first__actions">
      <button type="button" class="btn" :disabled="busy" @click="$emit('take')">Use this</button>
      <button type="button" class="btn quiet" @click="$emit('change')">Change…</button>
      <button type="button" class="btn quiet" @click="$emit('aside')">Not now</button>
    </div>
  </section>
</template>

<style scoped>
.first {
  display: grid;
  gap: 16px;
}
h1 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-medium);
}
.first__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
