<script setup lang="ts">
// The project whose work the page shows, in the bar beside its name. A tight bar has room for one
// of the two, and leaves the name of the page to a screen reader.
import InBar from '../ui/InBar.vue';
import ProjectMenu from './ProjectMenu.vue';
import { useProjectsStore } from './projects';

const projects = useProjectsStore();
</script>

<template>
  <InBar v-if="projects.several" place="beside"><ProjectMenu /></InBar>
</template>
