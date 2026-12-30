<script setup lang="ts">
// The issue that a new task is for: a row of its sheet.
import { computed } from 'vue';
import type { TaskAbout } from '../api/types.gen';
import { t } from '../i18n';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import { isClosable, issueName, placesOf } from './issues';

const about = defineModel<TaskAbout | null>({ required: true });

const workspace = useOpenWorkspaceStore();
const places = computed(() => placesOf(workspace.state));
const closing = computed(() => {
  if (!about.value || !isClosable(about.value, places.value)) return '';
  return about.value.tracker === 'linear' ? t('Closes in Linear once the work is on the default branch') : t('Closes on GitHub once the work is on the default branch');
});
const closes = computed({
  get: () => !!about.value?.closes,
  set: (on) => { if (about.value) about.value = { ...about.value, closes: on }; },
});
</script>

<template>
  <div v-if="about" class="option">
    <span class="option__name" aria-hidden="true">Issue</span>
    <a class="issue-line__issue" :href="about.url" target="_blank" rel="noopener" :title="about.title"><span>{{ issueName(about, places) }}</span> {{ about.title }}</a>
    <label v-if="closing" class="issue-line__closes" :title="closing"><input v-model="closes" type="checkbox" aria-label="Close issue"> Close</label>
    <button type="button" class="icon-btn sm" aria-label="Remove issue" title="Remove issue" @click="about = null"><AppIcon name="close" :size="14" /></button>
  </div>
</template>

<style scoped>
.issue-line__issue {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  line-height: max(20px, var(--touch));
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
  margin: 0 8px;
  min-height: var(--touch);
  color: var(--ink-2);
  cursor: pointer;
}
.issue-line__closes > input {
  margin: 0;
}
</style>
