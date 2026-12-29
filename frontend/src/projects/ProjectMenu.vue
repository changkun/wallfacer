<script setup lang="ts">
// The project whose work the page shows, in the bar over the page, and the way to the others.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import MarkTile from '../ui/MarkTile.vue';
import { mayChangeProject } from '../team/rights';
import { useTeamStore } from '../team/team';
import { ALL, useProjectsStore } from './projects';

const projects = useProjectsStore();
const team = useTeamStore();
const mayChange = computed(() => !team.board || mayChangeProject(team.board.view, projects.view));

const NEW = '+';
const EDIT = '…';
const items = computed<MenuItem[]>(() => {
  const row = ({ id, name }: { id: string; name: string }) => ({ id, label: name, checked: projects.view === id });
  return [
    { id: ALL, label: 'All projects', checked: projects.view === ALL },
    ...projects.open.map(row),
    ...projects.closed.map((p, i) => ({ ...row(p), hint: 'Closed', separated: i === 0 })),
    { id: NEW, label: 'New…', icon: 'add', separated: true },
    ...(projects.shown ? [mayChange.value ? { id: EDIT, label: 'Edit…', icon: 'edit' as const } : { id: EDIT, label: 'Details…', icon: 'docs' as const }] : []),
  ];
});
function choose(id: string) {
  if (id === NEW) projects.editing = {};
  else if (id === EDIT) projects.editing = { id: projects.view };
  else projects.show(id);
}
</script>

<template>
  <AppMenu :items="items" label="Projects" align="start" button-class="btn quiet project-menu" @select="choose">
    <MarkTile v-if="projects.shown" :name="projects.shown.name" :size="14" />
    <span>{{ projects.shown?.name ?? 'All projects' }}</span><AppIcon name="chevron-down" :size="12" />
  </AppMenu>
</template>

<style>
.project-menu {
  min-width: 0;
  max-width: 220px;
  color: inherit;
  font-size: inherit;
}
/* It comes first beside the name of the page, also where it comes later than the rest. */
.topbar__beside > .project-menu {
  order: -1;
}
.project-menu > span {
  overflow: hidden;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
  /* The line is as high as its letters, which cuts the ends of some. */
  line-height: 1.4;
}
</style>
