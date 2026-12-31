<script setup lang="ts">
// How far the accepted work of the task is, in each of its repositories.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { TaskShipping } from '../../api/types.gen';
import { pullsOf } from '../../landing/pulls';
import WorkWay from '../../shipping/WorkWay.vue';
import { useWhileSeen } from '../../ui/whileSeen';
import { call } from '../../stores/call';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { taskName } from '../dependencies';
import OpenSection from './OpenSection.vue';

const props = defineProps<{ task: TaskRecord }>();

const EVERY_MS = 30_000;
const shipping = useResource<TaskShipping>(async (signal) => {
  if (!props.task.branch_name) return { ways: [] };
  return call('GET /tasks/{id}/shipping', { id: props.task.id, signal });
}, { reloadOn: [() => props.task.branch_name, () => props.task.status] });
const ways = computed(() => shipping.data.value?.ways ?? []);
useWhileSeen(() => { if (ways.value.some((w) => w.pull || w.stages.some((s) => s.state === 'runs'))) void shipping.reload(); }, EVERY_MS);

/** Work that has landed is somewhere, which has its room until it is known where. */
const comes = computed(() => props.task.status === 'done' && !!props.task.branch_name && !!props.task.merges?.length && shipping.loading.value && !shipping.data.value);

// What the agent said last is an answer to what it was sent only when it is done.
const answer = computed(() => (props.task.status === 'waiting' ? props.task.result ?? '' : ''));
</script>

<template>
  <OpenSection v-if="comes || shipping.error.value" title="Shipping">
    <LoadState :of="shipping" :lines="2" failed="The shipping status could not be loaded." />
  </OpenSection>
  <OpenSection v-for="way in ways" :key="way.folder" :title="ways.length > 1 ? t('Shipping {0}', way.repository) : t('Shipping')">
    <WorkWay :way="way" :task="{ id: task.id, title: taskName(task) }" :pulls="pullsOf(task)" :answer="answer" @changed="shipping.reload()" />
  </OpenSection>
</template>
