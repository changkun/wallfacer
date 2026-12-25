<script setup lang="ts">
// The prompt of a task that has not been started, to be read and worked on in
// the chat. Looking at it changes nothing.
import { computed, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { useChatWindowStore } from '../chat/chatWindow';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import ReadingView from './ReadingView.vue';

const props = defineProps<{ id: string }>();
const tasks = useTaskStore();
const chat = useChatWindowStore();

const asked = useResource(async () => { await tasks.load(props.id); return true; }, { forgetOn: [() => props.id] });
watch(() => tasks.find(props.id), (now) => { if (now === undefined) void asked.reload(); });
const task = computed(() => tasks.find(props.id));
</script>

<template>
  <PageFrame :title="task ? taskName(task) : 'Task prompt'" width="full" class="prompt">
    <template v-if="task" #actions>
      <button type="button" class="btn ghost" @click="chat.show()">Change it in the chat</button>
      <RouterLink class="btn" :to="taskLink(id)">Open task</RouterLink>
    </template>
    <LoadState :of="asked" failed="The prompt could not be opened.">
      <template v-if="task">
        <p class="prompt__line"><span class="pill" :class="`pill-${TASK_STATUS[task.status].tone}`"><span class="pill-dot" />{{ TASK_STATUS[task.status].label }}</span> The prompt of a task</p>
        <ReadingView v-if="task.prompt.trim()" :key="id" :text="task.prompt" />
        <p v-else class="prompt__line">The task has no prompt.</p>
      </template>
      <p v-else-if="task === null" class="prompt__line">This task no longer exists.</p>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.prompt {
  max-width: 1160px;
}
.prompt__line {
  margin: 0 0 18px;
  color: var(--ink-3);
}
.prompt__line .pill {
  margin-right: 8px;
}
</style>
