<script setup lang="ts">
// The first letter of a workspace on the color of its name.
import { computed } from 'vue';
import { hueOf } from '../lib/hue';

const props = defineProps<{ name: string }>();
const initial = computed(() => [...props.name][0]?.toUpperCase());
</script>

<template>
  <span class="workspace-initial" :style="{ background: hueOf(name) }" aria-hidden="true">{{ initial }}</span>
</template>

<style scoped>
.workspace-initial {
  display: grid;
  place-items: center;
  flex: none;
  width: 18px;
  height: 18px;
  border-radius: var(--r-xs);
  color: var(--hue-fg);
  font: var(--fw-medium) var(--fs-10) / 1 var(--font-sans);
}
</style>
