<script setup lang="ts">
// The project whose work the page shows, in the bar beside its name. A tight bar has no room
// for it, so there it is a line where the page has it.
import { barIsTight } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import ProjectMenu from './ProjectMenu.vue';
import { useProjectsStore } from './projects';

defineOptions({ inheritAttrs: false });
const projects = useProjectsStore();
</script>

<template>
  <template v-if="projects.several">
    <div v-if="barIsTight" v-bind="$attrs"><ProjectMenu /></div>
    <InBar v-else place="beside"><ProjectMenu /></InBar>
  </template>
</template>
