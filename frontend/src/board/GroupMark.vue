<script setup lang="ts">
// What stands before the name of a group: the glyph of a state, the mark of a project or a
// tag, the portrait of a person, or the logo of a model.
import LogoMark from '../ui/LogoMark.vue';
import MarkTile from '../ui/MarkTile.vue';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { Head } from './columns';

defineProps<{ of: Head }>();
</script>

<template>
  <StateGlyph v-if="of.glyph" :glyph="of.glyph" label="" still />
  <PersonMark v-else-if="of.person" :name="of.person.name" :picture="of.person.picture" :size="16" />
  <LogoMark v-else-if="of.logo" :name="of.logo" plain :size="15" />
  <MarkTile v-else-if="of.tile" :name="of.tile" :size="16" />
</template>
