<script setup lang="ts">
// One icon of the set in icons.ts. It is decoration: the control around it
// carries the name, as text or as aria-label.
import { ICONS, type IconName } from './icons';

withDefaults(defineProps<{ name: IconName; size?: number }>(), { size: 16 });
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- the markup is the constant table above -->
  <svg
    class="app-icon" :class="{ 'app-icon--spin': name === 'spinner' }"
    :width="size" :height="size" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"
    v-html="ICONS[name]"
  />
</template>

<style scoped>
.app-icon {
  flex: none;
  /* In a text it stands on the line, at the height of the letters. */
  display: inline-block;
  vertical-align: -0.16em;
}
.app-icon--spin {
  animation: spin 0.8s linear infinite;
}
</style>
