<script setup lang="ts">
// A project in the navigation. On a phone the page of the project has the menu.
import { projectLink } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import NavRow from '../ui/NavRow.vue';
import { useProjectMenu } from './projectMenu';
import type { ProjectRow } from './projectRows';
import ProjectTile from './ProjectTile.vue';

const props = defineProps<{ row: ProjectRow; /** There is room for the tile alone. */ folded?: boolean }>();
const phone = useMedia(PHONE);
const { items, choose } = useProjectMenu(() => props.row.project);
</script>

<template>
  <NavRow
    :name="row.project.name" :to="projectLink(row.project.id)" :current="row.current" :sign="row.sign" :data-project="row.project.id"
    :items="folded || phone ? undefined : items" @select="choose"
  ><ProjectTile :project="row.project" /></NavRow>
</template>
