<script setup lang="ts">
// The tasks whose prompt can still be changed, the one that changed last first.
// Closed until the person opens it, so that the files keep the height.
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ago, count, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { getStored, setStored } from '../lib/storage';
import { useNow } from '../lib/useNow';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';

const emit = defineEmits<{ chosen: [] }>();
const OPEN_KEY = 'wallfacer-explorer-prompts-open';
const store = useTaskStore();
const router = useRouter();
const now = useNow();

const open = ref(getStored(OPEN_KEY) === '1');
watch(open, (on) => setStored(OPEN_KEY, on ? '1' : '0'));
const withWaiting = ref(false);

const tasks = computed(() => store.tasks
  .filter((t) => t.kind !== 'routine' && (t.status === 'backlog' || (withWaiting.value && t.status === 'waiting')))
  .sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at)));

function show(id: string) {
  void router.push(taskLink(id));
  emit('chosen');
}
</script>

<template>
  <section class="task-prompts" aria-label="Task prompts">
    <button type="button" class="task-prompts__head" :aria-expanded="open" @click="open = !open">
      <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="12" />
      Task prompts
      <span class="count">{{ count(tasks.length) }}</span>
    </button>
    <div v-if="open" class="task-prompts__body">
      <AppSwitch class="task-prompts__switch" label="Include waiting tasks" :on="withWaiting" @change="withWaiting = $event" />
      <button v-for="t in tasks" :key="t.id" type="button" class="task-prompts__task" :title="taskName(t)" @click="show(t.id)">
        <span class="task-prompts__name">{{ taskName(t) }}</span>
        <span class="task-prompts__facts" :title="`Changed ${dateTime(t.updated_at, now)}`">{{ TASK_STATUS[t.status].label }} · {{ ago(t.updated_at, now) }}</span>
      </button>
      <p v-if="!tasks.length" class="task-prompts__none">{{ withWaiting ? 'No task is in the backlog or waiting.' : 'No task is in the backlog.' }}</p>
    </div>
  </section>
</template>

<style scoped>
.task-prompts {
  flex: none;
  display: flex;
  flex-direction: column;
  max-height: 45%;
  border-top: 1px solid var(--rule);
}
.task-prompts__head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 14px 0 12px;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  cursor: pointer;
}
.task-prompts__head > svg {
  color: var(--ink-3);
}
.task-prompts__head:focus-visible,
.task-prompts__task:focus-visible {
  outline: 2px solid var(--accent-ring);
  outline-offset: -2px;
}
.task-prompts__head > .count {
  margin-left: auto;
}
.task-prompts__body {
  overflow-y: auto;
  padding: 0 6px 8px;
}
.task-prompts__switch {
  width: 100%;
  padding: 2px 8px 6px;
  color: var(--ink-2);
}
.task-prompts__task {
  display: block;
  width: 100%;
  padding: 5px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.task-prompts__task:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.task-prompts__name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.task-prompts__facts {
  font-size: var(--fs-10);
  color: var(--ink-3);
}
.task-prompts__none {
  margin: 0;
  padding: 4px 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
