<script setup lang="ts">
// The drawing of the workflow that a task runs, with what its agents have done so far.
import { computed } from 'vue';
import { useDefinitions } from '../../agents/definitions';
import { statesOf } from '../../agents/run';
import { coordinationOf, stagesOf } from '../../agents/workflow';
import WorkflowDrawing from '../../agents/WorkflowDrawing.vue';
import type { TaskRecord, TurnUsageRecord } from '../../api/types';
import { useNow } from '../../lib/useNow';

const props = defineProps<{ task: TaskRecord; usage: TurnUsageRecord[] }>();

const now = useNow();
const all = useDefinitions();
const flow = computed(() => all.data.value?.flows.find((f) => f.slug === props.task.flow_id));
const stages = computed(() => stagesOf(flow.value?.steps));
const states = computed(() => statesOf(props.task, props.usage, now.value));
</script>

<template>
  <WorkflowDrawing v-if="flow && stages.flat().length > 1" class="task-workflow" :stages="stages" :how="coordinationOf(flow)" :states="states" />
</template>

<style scoped>
.task-workflow {
  --behind: var(--bg-card);
}
</style>
