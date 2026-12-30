<script setup lang="ts">
// The mark of a project: its first letter on a color that follows from its ID, so that it keeps
// the color under another name.
import type { Project } from '../api/types';
import MarkTile from '../ui/MarkTile.vue';
import { hueOfProject } from './projects';

defineProps<{ project: Pick<Project, 'id' | 'name'>; size?: number }>();
</script>

<template><MarkTile :name="project.name" :hue="hueOfProject(project.id)" :size="size" /></template>
