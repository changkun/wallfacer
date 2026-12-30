<script setup lang="ts">
// The project that the page is about, in the bar: its name, how much of it is done, the way to its
// other chats, and what can be done with it.
import { computed, ref } from 'vue';
import type { Project } from '../api/types';
import { t } from '../i18n';
import { PHONE, useMedia } from '../lib/useSize';
import { mayChangeProject } from '../team/rights';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import type { MenuItem } from '../ui/AppMenu.vue';
import { barIsTight, useBarCommands, usePageHeading } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import RenameField from '../ui/RenameField.vue';
import { FIRST, useProjectsStore } from './projects';
import ProjectTile from './ProjectTile.vue';

const props = defineProps<{ project: Project; progress?: { done: number; of: number }; /** The other chats are shown now. */ history: boolean }>();
const emit = defineEmits<{ history: [] }>();

const projects = useProjectsStore();
const team = useTeamStore();
const phone = useMedia(PHONE);
const mayChange = computed(() => !team.board || mayChangeProject(team.board.view, props.project.id));
usePageHeading(() => true);
useBarCommands(() => [{ id: 'history', label: t('History'), icon: 'history', checked: props.history || undefined, run: () => emit('history') }]);

const renaming = ref(false);
const shutting = useAction((closed: boolean) => projects.change(props.project.id, { closed }), {
  failed: (closed) => (closed ? t('The project was not closed.') : t('The project was not reopened.')),
});
type Action = 'rename' | 'edit' | 'close' | 'reopen';
const menu = computed<MenuItem<Action>[]>(() => {
  if (!mayChange.value) return [{ id: 'edit', label: t('Details…'), icon: 'file' }];
  const { id, closed } = props.project;
  return [
    { id: 'rename', label: t('Rename'), icon: 'edit' },
    { id: 'edit', label: t('Goal…'), icon: 'file' },
    ...(closed ? [{ id: 'reopen', label: t('Reopen'), icon: 'restore', separated: true } as const] : []),
    ...(!closed && id !== FIRST ? [{ id: 'close', label: t('Close project'), icon: 'archive', separated: true } as const] : []),
  ];
});
const run: Record<Action, () => unknown> = {
  rename: () => { renaming.value = true; },
  edit: () => { projects.editing = { id: props.project.id }; },
  close: () => shutting.run(true),
  reopen: () => shutting.run(false),
};
</script>

<template>
  <InBar place="beside">
    <ProjectTile class="project-tile-of-head" :project="project" :size="phone ? 22 : 20" />
    <RenameField v-if="renaming" :name="project.name" label="Project name" failed="The project was not renamed." :rename="(name) => projects.change(project.id, { name })" @done="renaming = false" />
    <template v-else>
      <h1 class="project-name" :title="project.name">{{ project.name }}</h1>
      <span v-if="project.closed" class="project-progress">Closed</span>
      <span v-else-if="progress && !barIsTight" class="project-progress">{{ progress.done }} of {{ progress.of }} done</span>
    </template>
    <slot />
  </InBar>
  <InBar place="tools">
    <slot name="tools" />
    <button v-if="!barIsTight" type="button" class="icon-btn" :class="{ on: history }" aria-label="History" title="History" :aria-pressed="history" @click="emit('history')"><AppIcon name="history" /></button>
    <BarMenu :items="menu" label="Project actions" :disabled="shutting.busy()" @select="(what) => run[what]()" />
  </InBar>
</template>

<style scoped>
/* A tight bar has its buttons close to each other. */
.topbar--tight .project-tile-of-head {
  margin-right: 6px;
}
.project-name {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-strong);
  line-height: 1.4;
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.project-progress {
  flex: none;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
@media (max-width: 860px) {
  .project-name {
    font-size: var(--fs-lg);
  }
}
</style>
