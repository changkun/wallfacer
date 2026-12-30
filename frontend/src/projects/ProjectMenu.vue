<script setup lang="ts">
// The project whose work the page shows, in the bar over the page.
import { computed } from 'vue';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { ALL, hueOfProject, useProjectsStore } from './projects';
import ProjectTile from './ProjectTile.vue';

defineProps<{ small?: boolean }>();
const projects = useProjectsStore();
const name = computed(() => projects.shown?.name ?? t('All projects'));
const items = computed<MenuItem[]>(() => {
  const row = ({ id, name }: { id: string; name: string }) => ({ id, label: name, checked: projects.view === id });
  return [
    { id: ALL, label: t('All projects'), checked: projects.view === ALL },
    ...projects.open.map(row),
    ...projects.closed.map((p, i) => ({ ...row(p), hint: t('Closed'), separated: i === 0 })),
  ];
});
</script>

<template>
  <AppMenu v-if="small" :items="items" :label="t('Project: {0}', name)" icon="filter" :mark="projects.shown && { name, hue: hueOfProject(projects.shown.id) }" @select="projects.show" />
  <AppMenu v-else :items="items" label="Projects" align="start" button-class="btn quiet project-menu" @select="projects.show">
    <ProjectTile v-if="projects.shown" :project="projects.shown" :size="14" />
    <span>{{ name }}</span><AppIcon name="chevron-down" :size="12" />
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
  text-overflow: ellipsis;
  white-space: nowrap;
  /* The line is as high as its letters, which cuts the ends of some. */
  line-height: 1.4;
}
</style>
