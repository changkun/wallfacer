<script setup lang="ts">
// The tasks whose prompt can still be changed, the one that changed last first.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ago, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppSwitch from '../ui/AppSwitch.vue';
import PanelRow from './PanelRow.vue';
import PanelSection from './PanelSection.vue';

const emit = defineEmits<{ chosen: [] }>();
const store = useTaskStore();
const router = useRouter();
const now = useNow();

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
  <PanelSection title="Task prompts" :count="tasks.length" kept="wallfacer-explorer-prompts-open">
    <AppSwitch class="task-prompts__switch" label="Include waiting tasks" :on="withWaiting" @change="withWaiting = $event" />
    <PanelRow
      v-for="t in tasks" :key="t.id" :name="taskName(t)" :facts="`${TASK_STATUS[t.status].label} · ${ago(t.updated_at, now)}`" :more="`Changed ${dateTime(t.updated_at, now)}`"
      @click="show(t.id)"
    />
    <p v-if="!tasks.length" class="task-prompts__none">{{ withWaiting ? 'No task is in the backlog or waiting.' : 'No task is in the backlog.' }}</p>
  </PanelSection>
</template>

<style scoped>
.task-prompts__switch {
  width: 100%;
  padding: 2px 8px 6px;
  color: var(--ink-2);
}
.task-prompts__none {
  margin: 0;
  padding: 4px 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
