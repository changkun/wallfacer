<script setup lang="ts">
// How far the accepted work of the task is, in each of its repositories. Before
// that, a pull request can be opened by hand.
import { computed } from 'vue';
import { api } from '../../api/client';
import type { Full, TaskRecord } from '../../api/types';
import type { TaskShipping } from '../../api/types.gen';
import WorkWay from '../../shipping/WorkWay.vue';
import { useWhileSeen } from '../../ui/whileSeen';
import { inWorkspace } from '../../stores/openWorkspace';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { taskName } from '../dependencies';
import OpenPull from './OpenPull.vue';

const props = defineProps<{ task: TaskRecord }>();

const EVERY_MS = 30_000;
const shipping = useResource<Full<TaskShipping>>(async (signal) => {
  if (!props.task.branch_name) return { ways: [] };
  return api('GET', inWorkspace(`/tasks/${props.task.id}/shipping`), undefined, signal);
}, { reloadOn: [() => props.task.branch_name, () => props.task.status] });
const ways = computed(() => shipping.data.value?.ways ?? []);
useWhileSeen(() => { if (ways.value.some((w) => w.pull || w.stages.some((s) => s.state === 'runs'))) void shipping.reload(); }, EVERY_MS);

// What the agent said last is an answer to what it was sent only when it is done.
const answer = computed(() => (props.task.status === 'waiting' ? props.task.result ?? '' : ''));
</script>

<template>
  <section v-if="ways.length || shipping.error.value">
    <LoadState :of="shipping" :lines="2" failed="How far the work is could not be loaded.">
      <template #default>
        <div v-for="way in ways" :key="way.folder" class="shipping">
          <h3>{{ ways.length > 1 ? `Shipping ${way.repository}` : 'Shipping' }}</h3>
          <WorkWay :way="way" :task="{ id: task.id, title: taskName(task) }" :answer="answer" @changed="shipping.reload()" />
        </div>
      </template>
    </LoadState>
  </section>
  <OpenPull v-if="shipping.data.value && !ways.some((w) => w.pull || w.commit)" :task="task" @opened="shipping.reload()" />
</template>

<style scoped>
.shipping + .shipping {
  margin-top: 20px;
}
h3 {
  margin: 0 0 4px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
</style>
