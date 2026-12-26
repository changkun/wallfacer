<script setup lang="ts">
// The issue that a new task is for.
import { computed } from 'vue';
import type { TaskAbout } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import { aboutName, isAt } from './issues';

const about = defineModel<TaskAbout | null>({ required: true });

const workspace = useOpenWorkspaceStore();
const pages = computed(() => workspace.state?.github ?? []);
// Only a commit in the repository of the issue can close it.
const closable = computed(() => !!about.value && isAt(about.value.url, pages.value));
const closes = computed({
  get: () => !!about.value?.closes,
  set: (on) => { if (about.value) about.value = { ...about.value, closes: on }; },
});
</script>

<template>
  <div v-if="about" class="issue-line">
    <AppIcon name="issue" :size="14" />
    <a class="issue-line__issue" :href="about.url" target="_blank" rel="noopener" :title="about.title"><span>{{ aboutName(about, pages) }}</span> {{ about.title }}</a>
    <label v-if="closable" class="issue-line__closes" title="GitHub closes it when the work is on the default branch of the repository"><input v-model="closes" type="checkbox"> Close it when the work lands</label>
    <button type="button" class="icon-btn sm" aria-label="The task is not for this issue" title="The task is not for this issue" @click="about = null"><AppIcon name="close" :size="12" /></button>
  </div>
</template>

<style scoped>
.issue-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  margin-top: -6px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.issue-line__issue {
  flex: 1 1 180px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ink);
  text-decoration: none;
}
.issue-line__issue:hover {
  text-decoration: underline;
}
.issue-line__issue > span {
  color: var(--ink-3);
}
.issue-line__closes {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-2);
  cursor: pointer;
}
.issue-line__closes > input {
  margin: 0;
}
</style>
