<script setup lang="ts">
// A task that the agent proposes. A press on it shows what the agent of the task will be
// told; once it is one, its state, and a press opens it.
import { computed, nextTick, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import AgentText from '../files/AgentText.vue';
import { t } from '../i18n';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import type { ProposedTask } from './proposals';
import { stateOf } from '../task/state';

const props = defineProps<{
  chat: string;
  task: ProposedTask;
  /** What it became, if anything. */
  made?: Task;
  /** Whether that is known. */
  known: boolean;
  /** The folders whose files it names. */
  folders: string[];
}>();
const tasks = useTaskStore();

const row = ref<HTMLElement | null>(null);
const making = useAction(async (start: boolean) => {
  const { title, text: prompt, id: proposal } = props.task;
  const task = await call('POST /tasks', { body: { title, prompt, from_chat: { chat: props.chat, proposal }, ...(start && { start }) } });
  tasks.put(task);
  await nextTick();
  row.value?.querySelector('a')?.focus(); // the button that was pressed is gone
}, { failed: t('The task was not created.') });
const status = computed(() => props.made && (props.made.queued_at ? { ...TASK_STATUS.backlog, label: t('Starts next') } : stateOf(props.made)));
</script>

<template>
  <div ref="row" class="proposed">
    <RouterLink v-if="made" class="proposed__line" :to="taskLink(made.id)">
      <AppIcon name="board" :size="14" />
      <span class="proposed__kind">Task</span>
      <span class="proposed__title">{{ taskName(made) }}</span>
      <span class="proposed__state" :data-tone="status!.tone">{{ status!.label }}</span>
      <AppIcon name="chevron-right" :size="14" />
    </RouterLink>
    <details v-else>
      <summary class="proposed__line">
        <AppIcon class="proposed__fold" name="chevron-right" :size="14" />
        <span class="proposed__kind">Task</span>
        <span class="proposed__title">{{ task.title }}</span>
        <span class="proposed__do">
          <button type="button" class="btn quiet" :disabled="!known || making.busy()" @click.prevent="making.run(false)">Add</button>
          <button type="button" class="btn quiet lead" :disabled="!known || making.busy()" @click.prevent="making.run(true)">Start</button>
        </span>
      </summary>
      <AgentText class="proposed__text" :text="task.text" :folders="folders" />
    </details>
  </div>
</template>

<style scoped>
.proposed {
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
/* Several in a row are one list. */
.proposed:has(+ .proposed) {
  border-end-start-radius: 0;
  border-end-end-radius: 0;
}
.proposed + .proposed {
  margin-top: calc(-1px - var(--answer-gap));
  border-start-start-radius: 0;
  border-start-end-radius: 0;
}
.proposed__line {
  display: flex;
  flex-wrap: wrap;
  align-content: center;
  align-items: baseline; /* a long title has two lines, and the rest stands on the first */
  gap: 4px 8px;
  box-sizing: border-box;
  min-height: 40px;
  padding: 3px 8px 3px 12px;
  border-radius: inherit;
  font-size: var(--fs-base);
  color: var(--ink);
  list-style: none;
  text-decoration: none;
  cursor: pointer;
}
.proposed__line:hover {
  background: var(--bg-hover);
}
.proposed__line::-webkit-details-marker {
  display: none;
}
.proposed__line > svg {
  flex: none;
  translate: 0 2px; /* to the middle of the letters */
  color: var(--ink-3);
}
.proposed__kind {
  flex: none;
  color: var(--ink-3);
}
.proposed__title {
  flex: 1 1 200px;
  min-width: 0;
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
.proposed > details {
  border-radius: inherit;
}
.proposed__state {
  flex: none;
  color: var(--ink-3);
}
.proposed__state[data-tone="ok"] { color: var(--ok-ink); }
.proposed__state[data-tone="merged"] { color: var(--purple-ink); }
.proposed__state[data-tone="warn"] { color: var(--warn-ink); }
.proposed__state[data-tone="err"] { color: var(--err-ink); }
.proposed__state[data-tone="run"] { color: var(--run-ink); }
.proposed__do {
  display: flex;
  flex: none;
  gap: 4px;
  margin-left: auto;
}
.proposed__fold {
  transition: rotate var(--dur-hover);
}
[open] > summary > .proposed__fold {
  rotate: 90deg;
}
.proposed__text {
  padding: 2px 14px 12px 34px;
  font-size: var(--fs-base);
  line-height: 1.55;
  color: var(--ink-2);
}
</style>
