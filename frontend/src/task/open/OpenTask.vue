<script setup lang="ts">
// The task that the address names, over the page that it was opened on. That page is still there
// below it, as it was left. Whoever shows both hides the page while the address names a task
// (taskIn), and has nothing of it in the bar.
import { computed, watch } from 'vue';
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router';
import { taskIn } from '../../lib/links';
import { useCameFrom } from '../../shell/cameFrom';
import { useTaskStore } from '../../stores/tasks';
import { reason } from '../../ui/action';
import { useDialogStore } from '../../ui/dialog';
import LoadingLines from '../../ui/LoadingLines.vue';
import TaskPage from './TaskPage.vue';

const route = useRoute();
const router = useRouter();
const tasks = useTaskStore();
const dialog = useDialogStore();

const id = computed(() => taskIn(route));
const task = computed(() => (id.value ? tasks.find(id.value) : null));
const tab = computed(() => (typeof route.query.tab === 'string' ? route.query.tab : ''));
const showTab = (to: string) => router.replace({ path: route.path, query: { ...route.query, tab: to } });

/** The page below the task, with nothing open. */
const below = computed((): RouteLocationRaw => {
  const { task: _task, tab: _tab, ...query } = route.query;
  return { path: route.path, query };
});
const { leave } = useCameFrom({ id: () => id.value, isOne: (to) => !!taskIn(to), below: () => below.value });

watch(id, async (now) => {
  if (!now) return;
  let problem = 'This task is not in this workspace. It may have been deleted.';
  try {
    // Asked again when the workspace was switched before the answer came.
    while (id.value === now && tasks.find(now) === undefined) await tasks.load(now);
  } catch (e) {
    problem = reason(e);
  }
  if (id.value !== now || tasks.find(now)) return;
  leave();
  await dialog.alert(problem, 'Task not found');
}, { immediate: true });

watch(task, (now, was) => {
  if (now || !was || was.id !== id.value) return;
  // It was deleted while it was open. In another workspace that was opened meanwhile there is no
  // such task, and where the person came from is in the last one.
  if (now === null) leave();
  else void router.replace(below.value);
});
</script>

<template>
  <TaskPage v-if="task" :key="task.id" :task="task" :tab="tab" @update:tab="showTab" @leave="leave" />
  <main v-else-if="id" class="opening" aria-label="Task"><LoadingLines /></main>
</template>

<style scoped>
.opening {
  position: absolute;
  inset: 0;
  padding: calc(24px + var(--under-bar, 0px)) max(20px, calc((100% - 760px) / 2)) 0;
}
</style>
