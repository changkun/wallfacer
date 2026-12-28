<script setup lang="ts">
// The prompts of the tasks that have not been started, listed like the specs.
// A prompt opens where a spec would, and can be worked on in the chat.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { TaskPromptEntry, TaskStatus } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import { promptLink } from '../lib/links';
import { getStored, setStored } from '../lib/storage';
import { useProjectsStore } from '../projects/projects';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const OPEN_KEY = 'wallfacer-task-prompts-expanded';
const WAITING_KEY = 'wallfacer-task-prompts-waiting';

const router = useRouter();
const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const tasks = useTaskStore();
const projects = useProjectsStore();

const open = ref(getStored(OPEN_KEY) === '1');
const waiting = ref(getStored(WAITING_KEY) === '1');
function toggle() {
  open.value = !open.value;
  setStored(OPEN_KEY, open.value ? '1' : '0');
}
function includeWaiting(on: boolean) {
  waiting.value = on;
  setStored(WAITING_KEY, on ? '1' : '0');
}

// What decides whether a task is in the list, and under which name.
const board = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}:${t.title}`).join());
const prompts = useResource(
  async (signal) => (await api<TaskPromptEntry[] | null>('GET', inWorkspace(`/explorer/task-prompts${waiting.value ? '?status=backlog,waiting' : ''}`), undefined, signal)) ?? [],
  { reloadOn: [board, waiting], forgetOn: [() => workspace.foldersKey] },
);
const shown = computed(() => (prompts.data.value ?? []).filter((e) => projects.shows(tasks.find(e.task_id)?.project)));
const status = (entry: TaskPromptEntry) => TASK_STATUS[entry.status as TaskStatus];
</script>

<template>
  <section class="prompts">
    <button type="button" class="prompts__head" :aria-expanded="open" @click="toggle">
      <AppIcon name="chevron-right" :size="12" :class="{ 'is-open': open }" /> Task prompts
      <span v-if="shown.length" class="prompts__count">{{ shown.length }}</span>
    </button>
    <template v-if="open">
      <AppSwitch class="prompts__waiting" :on="waiting" label="Include waiting tasks" @change="includeWaiting" />
      <LoadState :of="prompts" failed="The prompts could not be loaded." :is-empty="() => !shown.length">
        <template #empty><p class="prompts__none">{{ waiting ? 'No tasks in the backlog or waiting.' : 'No tasks in the backlog.' }}</p></template>
        <template #default>
          <button
            v-for="entry in shown" :key="entry.task_id" type="button" class="prompts__item" :class="{ 'is-current': specs.focusedTaskId === entry.task_id }"
            :aria-current="specs.focusedTaskId === entry.task_id ? 'page' : undefined" :title="`${entry.title}\n${status(entry)?.label ?? ''}`" @click="router.push(promptLink(entry.task_id))"
          >
            <span class="prompts__dot" :class="{ 'is-waiting': entry.status === 'waiting' }" aria-hidden="true" />
            <span class="prompts__name">{{ entry.title || 'Untitled task' }}</span>
          </button>
        </template>
      </LoadState>
    </template>
  </section>
</template>

<style scoped>
.prompts {
  padding-bottom: 8px;
  border-bottom: 1px solid var(--rule);
}
.prompts__head,
.prompts__item {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.prompts__head {
  color: var(--ink);
  font-weight: var(--fw-medium);
}
.prompts__head svg {
  color: var(--ink-3);
  transition: transform var(--dur-hover) var(--ease-fluid);
}
.prompts__head svg.is-open {
  transform: rotate(90deg);
}
.prompts__head:hover,
.prompts__item:hover {
  background: var(--bg-hover);
}
.prompts__item.is-current {
  background: var(--bg-active);
  color: var(--ink);
}
.prompts__count {
  margin-left: auto;
  font-size: var(--fs-10);
  font-weight: 400;
  color: var(--ink-3);
}
.prompts__waiting {
  width: 100%;
  padding: 4px 8px 6px 26px;
  font-size: var(--fs-sm);
  color: var(--ink-2);
}
.prompts__item {
  padding-left: 26px;
}
.prompts__dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ink-4);
}
.prompts__dot.is-waiting {
  background: var(--warn);
}
.prompts__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.prompts__none {
  margin: 0;
  padding: 4px 8px 4px 26px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
