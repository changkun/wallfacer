<script setup lang="ts">
// A project in the navigation. What it says gives way to its menu while the row is pointed at; on
// a phone the page of the project has the menu.
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import { projectLink } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import AppMenu from '../ui/AppMenu.vue';
import PageSign from '../ui/PageSign.vue';
import { spoken } from '../ui/pageSign';
import { useProjectMenu } from './projectMenu';
import type { ProjectRow } from './projectRows';
import ProjectTile from './ProjectTile.vue';

const props = defineProps<{ row: ProjectRow; /** There is room for the tile alone. */ folded?: boolean }>();
const phone = useMedia(PHONE);
const open = ref(false);
const { items, choose } = useProjectMenu(() => props.row.project);
</script>

<template>
  <li class="project-row" :class="{ 'project-row--menu': open }" :data-project="row.project.id" @contextmenu.prevent="open = !folded && !phone">
    <RouterLink
      :to="projectLink(row.project.id)" class="nav-btn" :class="{ active: row.current }" :aria-current="row.current ? 'page' : undefined"
      :title="row.project.name" :aria-label="spoken(row.project.name, row.sign)"
    >
      <span class="nav-ico"><ProjectTile :project="row.project" /></span>
      <span class="nav-label">{{ row.project.name }}</span>
      <PageSign v-if="row.sign" :sign="row.sign" />
    </RouterLink>
    <AppMenu v-if="!folded && !phone" v-model:open="open" :items="items" :label="`More for “${row.project.name}”`" button-class="icon-btn sm project-row__more" @select="choose" />
  </li>
</template>

<style scoped>
.project-row {
  position: relative;
}
.project-row > :deep(.project-row__more) {
  position: absolute;
  top: calc(50% - 12px);
  right: 7px;
  opacity: 0;
}
/* The button takes the place of the sign, and is reachable by the keyboard before it is seen. */
.project-row:hover > :deep(.project-row__more) {
  opacity: 1;
}
.project-row:focus-within > :deep(.project-row__more),
.project-row--menu > :deep(.project-row__more) {
  opacity: 1;
}
.project-row:has(> .project-row__more):hover :deep(.page-sign) {
  visibility: hidden;
}
.project-row:has(> .project-row__more):focus-within :deep(.page-sign),
.project-row--menu :deep(.page-sign) {
  visibility: hidden;
}
</style>
