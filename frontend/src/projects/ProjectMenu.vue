<script setup lang="ts">
// The project whose work the page shows, in the bar over the page, and the way to the others.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { ALL, useProjectsStore } from './projects';

const projects = useProjectsStore();

const NEW = '+';
const EDIT = '…';
const items = computed<MenuItem[]>(() => {
  const row = ({ id, name }: { id: string; name: string }) => ({ id, label: name, checked: projects.view === id });
  return [
    { id: ALL, label: 'All projects', checked: projects.view === ALL },
    ...projects.open.map(row),
    ...projects.closed.map((p, i) => ({ ...row(p), hint: 'Closed', separated: i === 0 })),
    { id: NEW, label: 'New project…', icon: 'add', separated: true },
    ...(projects.shown ? [{ id: EDIT, label: 'Edit this project…', icon: 'edit' as const }] : []),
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
.project-menu > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
