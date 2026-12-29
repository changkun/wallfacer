<script lang="ts">
import type { Glyph } from '../lib/labels';
import type { IconName } from './icons';

/** What is drawn in front of the name of something: its state, or the icon of what has none. */
export interface Mark {
  glyph?: Glyph;
  /** How much of a glyph for a part is closed. */
  share?: number;
  icon?: IconName;
  /** The name of the state, which is spoken. */
  label?: string;
}
</script>

<script setup lang="ts">
import AppIcon from './AppIcon.vue';
import StateGlyph from './StateGlyph.vue';

withDefaults(defineProps<{ mark: Mark; size?: number }>(), { size: 16 });
</script>

<template>
  <StateGlyph v-if="mark.glyph" :glyph="mark.glyph" :share="mark.share" :label="mark.label" :size="size" />
  <AppIcon v-else-if="mark.icon" :name="mark.icon" :size="size" />
</template>
