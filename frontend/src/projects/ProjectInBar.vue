<script setup lang="ts">
// The project whose work the page shows, in the bar beside its name. A tight bar has room for one
// of the two, and leaves the name of the page to a screen reader.
import InBar from '../ui/InBar.vue';
import ProjectMenu from './ProjectMenu.vue';
import { useProjectsStore } from './projects';

defineProps<{ /** Its mark alone, at the right: the names of other pages have the room. */ small?: boolean }>();
const projects = useProjectsStore();
</script>

<template>
  <InBar v-if="projects.several" :place="small ? 'tools' : 'beside'"><ProjectMenu :small="small" /></InBar>
</template>
