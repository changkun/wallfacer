<script setup lang="ts" generic="V extends string">
// A choice of few, side by side: two to four words, one of them chosen. A
// choice of more is an AppSelect.
import { vMarker } from './motion';

defineProps<{
  label: string;
  options: readonly { value: V; label: string }[];
  compact?: boolean;
}>();
const chosen = defineModel<V>({ required: true });
</script>

<template>
  <div v-marker class="seg" :class="{ compact }" role="group" :aria-label="label">
    <button
      v-for="o in options" :key="o.value" type="button" class="seg-btn" :class="{ on: chosen === o.value }"
      :aria-pressed="chosen === o.value" @click="chosen = o.value"
    >{{ o.label }}</button>
  </div>
</template>
