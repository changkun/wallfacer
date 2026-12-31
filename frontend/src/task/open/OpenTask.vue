<script setup lang="ts">
// The task that the address names, over the page that it was opened on. That page is still there, as
// it was left: beside the task, which is a panel at the right, or below it, when the task has all of
// the page (place.ts). Whoever shows both hides the page then (useIsBelow), and has nothing of it in
// the bar.
//
// The panel is closed, and the page beside it stays. From all of the page the way back leads to where
// the person came from, which can be another page: from one task to the next it stays the same, and
// Back of the browser goes through the tasks one by one. From a part it leads to the task that it is a
// part of. A panel has the way back in its head where it leads elsewhere than to the page beside it.
import { computed, shallowRef, watch } from 'vue';
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router';
import { t } from '../../i18n';
import { taskIn, taskLink } from '../../lib/links';
import { usePlaceName } from '../../shell/placeName';
import { useTaskStore } from '../../stores/tasks';
import { reason } from '../../ui/action';
import { useOneThing, type WayBack } from '../../ui/bar';
import { useDialogStore } from '../../ui/dialog';
import LoadingLines from '../../ui/LoadingLines.vue';
import { taskName } from '../dependencies';
import { useTaskPlaceStore } from './place';
import TaskPage from './TaskPage.vue';
import TaskPlace from './TaskPlace.vue';

const route = useRoute();
const router = useRouter();
const tasks = useTaskStore();
const dialog = useDialogStore();
const place = useTaskPlaceStore();

const id = computed(() => taskIn(route));
const task = computed(() => (id.value ? tasks.find(id.value) : null));
const tab = computed(() => (typeof route.query.tab === 'string' ? route.query.tab : ''));
const showTab = (to: string) => router.replace({ path: route.path, query: { ...route.query, tab: to } });

/** The address before this one in the history of the tab. A reload keeps it. */
const before = () => { const at = router.options.history.state.back; return typeof at === 'string' ? at : ''; };
/** Where the person came from, unless it was from outside of the console. */
const from = shallowRef('');
watch(id, (now, was) => {
  const at = before();
  if (!now || !was) from.value = '';
  // The next one that is opened is a panel again.
  if (!now && was) place.fill(false);
  if (now && at && !taskIn(router.resolve(at))) from.value = at;
}, { immediate: true, flush: 'sync' });

/** The page below the task, with nothing open. */
const below = computed((): RouteLocationRaw => {
  const { task: _task, tab: _tab, ...query } = route.query;
  return { path: route.path, query };
});
/** The task that the open one is a part of. */
const lead = computed(() => task.value?.part && tasks.find(task.value.part.lead));
watch(() => task.value?.part?.lead, (of) => {
  if (of) tasks.load(of).catch(() => { /* The way back leads to the page then. */ });
}, { immediate: true });
function leavePart(to: string) {
  if (taskIn(router.resolve(before())) === to) router.back();
  else void router.push(taskLink(to));
}

/** To the page beside the panel, whose own tab is not in the address while a task is open. */
function close() {
  const [now, was] = [below.value, before()].map((at) => router.resolve(at));
  const isSame = was.path === now.path && Object.keys({ ...was.query, ...now.query }).every((key) => key === 'tab' || was.query[key] === now.query[key]);
  if (isSame) router.back();
  else void router.replace(below.value);
}
function goBack() {
  if (lead.value) leavePart(lead.value.id);
  else if (from.value && from.value === before()) router.back();
  else void router.replace(from.value || below.value);
}
const leave = () => { if (place.whole || lead.value) goBack(); else close(); };
const nameOf = usePlaceName();
const page = computed(() => nameOf(from.value ? router.resolve(from.value) : route));
const back = computed<WayBack>(() => ({
  label: lead.value ? taskName(lead.value) : page.value ?? t('Back'), to: lead.value ? taskLink(lead.value.id) : from.value || below.value, over: true, named: !!lead.value, leave: goBack,
}));
useOneThing(() => (id.value && place.whole ? back.value : undefined));
/** It leads elsewhere than to the page beside the panel. */
const isElsewhere = computed(() => !!lead.value || (!!from.value && router.resolve(from.value).path !== route.path));

watch(id, async (now) => {
  if (!now) return;
  let problem = t('This task is not in this workspace. It may have been deleted.');
  try {
    // Asked again when the workspace was switched before the answer came.
    while (id.value === now && tasks.find(now) === undefined) await tasks.load(now);
  } catch (e) {
    problem = reason(e);
  }
  if (id.value !== now || tasks.find(now)) return;
  leave();
  await dialog.alert(problem, t('Task not found'));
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
  <TaskPlace v-if="id" :of="task?.id">
    <TaskPage v-if="task" :key="task.id" :task="task" :tab="tab" :back="isElsewhere ? back : undefined" @update:tab="showTab" @leave="leave" @close="close" />
    <section v-else class="opening" :role="place.whole ? 'main' : undefined" aria-label="Task"><LoadingLines /></section>
  </TaskPlace>
</template>

<style scoped>
.opening {
  position: absolute;
  inset: 0;
  padding: calc(24px + var(--under-bar, 0px)) max(20px, calc((100% - 760px) / 2)) 0;
}
</style>
