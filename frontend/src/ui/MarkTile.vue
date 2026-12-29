<script setup lang="ts">
// The mark of something that people name: a workspace, a project, an agent, a workflow, a note.
// The color follows the name; what it shows is an icon, or the first letter.
import { computed } from 'vue';
import { hueOf } from '../lib/hue';
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';

const props = withDefaults(defineProps<{ name: string; icon?: IconName; size?: number }>(), { icon: undefined, size: 18 });
const initial = computed(() => [...props.name.trim()][0]?.toUpperCase());
</script>

<template>
  <span
    class="mark-tile" :class="{ 'mark-tile--large': size > 22 }" :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${Math.round(size * 0.58)}px`, background: hueOf(name) }"
    aria-hidden="true"
  ><AppIcon v-if="icon" :name="icon" :size="Math.round(size * 0.58)" /><template v-else>{{ initial }}</template></span>
</template>

<style scoped>
.mark-tile {
  display: inline-grid;
  place-items: center;
  flex: none;
  border-radius: var(--r-xs);
  color: var(--hue-fg);
  font-family: var(--font-sans);
  font-weight: var(--fw-medium);
  line-height: 1;
}
.mark-tile--large {
  border-radius: var(--r-sm);
}
</style>
