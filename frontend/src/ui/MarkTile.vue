<script setup lang="ts">
// The mark of something that people name: a workspace, a project, an agent, a workflow, a note.
// The color follows the name, unless its owner has another reason for one; what it shows is an
// icon, or the first letter. A quiet one is grey, for what is nobody's name.
import { computed } from 'vue';
import { hueOf } from '../lib/hue';
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';

const props = withDefaults(defineProps<{ name: string; icon?: IconName; size?: number; hue?: string; quiet?: boolean }>(), { icon: undefined, size: 18, hue: undefined });
const initial = computed(() => [...props.name.trim()][0]?.toUpperCase());
</script>

<template>
  <span
    class="mark-tile" :class="[size > 40 ? 'mark-tile--largest' : size > 22 ? 'mark-tile--large' : '', { 'mark-tile--quiet': quiet }]" :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${Math.round(size * 0.54)}px`, background: quiet ? undefined : hue ?? hueOf(name) }"
    aria-hidden="true"
  ><AppIcon v-if="icon" :name="icon" :size="Math.round(size * 0.54)" /><template v-else>{{ initial }}</template></span>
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
.mark-tile--quiet {
  background: var(--bg-active);
  color: var(--ink-2);
}
.mark-tile--large {
  border-radius: var(--r-sm);
}
.mark-tile--largest {
  border-radius: var(--r-lg);
}
</style>
