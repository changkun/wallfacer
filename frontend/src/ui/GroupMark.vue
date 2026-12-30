<script setup lang="ts">
// What stands before the name of a group: the glyph of a state, the mark of a project or a
// tag, the portrait of a person, or the logo of a model.
import type { Head } from './groups';
import LogoMark from './LogoMark.vue';
import MarkTile from './MarkTile.vue';
import PersonMark from './PersonMark.vue';
import StateGlyph from './StateGlyph.vue';

defineProps<{ of: Head; /** Nothing is in the group. */ empty?: boolean }>();
</script>

<template>
  <StateGlyph v-if="of.glyph" :glyph="of.glyph" :share="of.share" label="" :still="empty" />
  <PersonMark v-else-if="of.person" :name="of.person.name" :picture="of.person.picture" :size="16" />
  <LogoMark v-else-if="of.logo" :name="of.logo" plain :size="15" />
  <MarkTile v-else-if="of.tile" :name="of.tile" :hue="of.hue" :size="16" />
</template>
