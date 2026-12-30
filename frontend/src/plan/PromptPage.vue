<script setup lang="ts">
// The prompt of a task that has not been started, to be read and worked on in
// the chat, which is about it while it is open. Looking at it changes nothing.
import { computed, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AtFoot from '../ui/AtFoot.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import ReadingView from './ReadingView.vue';
import StateLine from './StateLine.vue';

const props = defineProps<{ id: string }>();
const tasks = useTaskStore();

const asked = useResource(async () => { await tasks.load(props.id); return true; }, { forgetOn: [() => props.id] });
watch(() => tasks.find(props.id), (now) => { if (now === undefined) void asked.reload(); });
const task = computed(() => tasks.find(props.id));
</script>

<template>
  <PageFrame :title="task ? taskName(task) : t('Task')" width="text">
    <StateLine v-if="task" class="prompt__state" :glyph="TASK_STATUS[task.status].glyph" :label="TASK_STATUS[task.status].label">
      <AtFoot v-slot="{ there }" as="step"><RouterLink class="btn" :class="{ sm: !there }" :to="taskLink(id)" aria-label="Open task">Open</RouterLink></AtFoot>
    </StateLine>
    <LoadState :of="asked" failed="The task could not be opened.">
      <template v-if="task">
        <ReadingView v-if="task.prompt.trim()" :key="id" :text="task.prompt" />
        <p v-else class="prompt__line">This task has no text.</p>
      </template>
      <p v-else-if="task === null" class="prompt__line">This task no longer exists.</p>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
/* The line belongs to the title above it. */
.prompt__state {
  margin: -8px 0 16px;
}
.prompt__line {
  margin: 0 0 18px;
  color: var(--ink-3);
}
</style>
