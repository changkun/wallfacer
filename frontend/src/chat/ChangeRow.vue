<script setup lang="ts">
// One change of the board that the agent of a chat has written: what it does, and the button that does
// it, or what became of it. A new task and a message fold out what they say.
import { computed, nextTick, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ChatChange, ChatChangeKind, Task } from '../api/types';
import AgentText from '../files/AgentText.vue';
import { fromServer, t } from '../i18n';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { startOf, stateOf } from '../task/state';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useChatStore } from './chats';

const props = defineProps<{
  chat: string;
  change: ChatChange;
  /** The task that was made of it, if any. */
  made?: Task;
  /** The folders whose files it names. */
  folders: string[];
}>();
const chats = useChatStore();
const tasks = useTaskStore();

/** What the button says, and what stands in its place when it is done and when it is not possible. */
const WORDS: Record<ChatChangeKind, { does: string; done: string; not: string }> = {
  task: { does: t('Add'), done: t('Added'), not: t('Not added') },
  start: { does: t('Start'), done: t('Started'), not: t('Not started') },
  message: { does: t('Send'), done: t('Sent'), not: t('Not sent') },
  after: { does: t('Apply'), done: t('Applied'), not: t('Not applied') },
  first: { does: t('Apply'), done: t('Applied'), not: t('Not applied') },
  stop: { does: t('Stop'), done: t('Stopped'), not: t('Not stopped') },
  cancel: { does: t('Cancel task'), done: t('Cancelled'), not: t('Not cancelled') },
  unread: { does: '', done: '', not: t('Not possible') },
};

const row = ref<HTMLElement | null>(null);
const doing = useAction(async (start: boolean) => {
  await chats.apply(props.chat, props.change, start);
  await nextTick();
  row.value?.querySelector<HTMLElement>('a, summary')?.focus(); // the button that was pressed is gone
}, { failed: t('The board was not changed.') });

const isTask = computed(() => props.change.kind === 'task');
const folds = computed(() => isTask.value || props.change.kind === 'message');
/** Where the server knows no task, the reason says all that there is to say. */
const why = computed(() => fromServer(props.change.why ?? ''));
const title = computed(() => props.change.title || (props.change.kind === 'unread' ? props.change.text : ''));
const kind = computed(() => (isTask.value ? t('Task') : props.change.kind === 'message' ? t('Message') : ''));
/** What the title does not say. */
const more = computed(() => {
  const { kind, after } = props.change;
  if (kind === 'first') return t('to the top of the backlog');
  return after?.length ? t('after {0}', after.map((a) => a.title || a.task).join(', ')) : '';
});
/** Whether a task was made of it that nobody has deleted. One that is archived is known a moment later. */
const isThere = computed(() => !!props.made || (isTask.value && props.change.state === 'done' && tasks.find(props.change.task!) !== null));
const state = computed(() => {
  if (props.made) return props.made.status === 'backlog' && startOf(props.made) ? { ...TASK_STATUS.backlog, label: startOf(props.made) } : stateOf(props.made);
  if (props.change.state === 'done' && (!isTask.value || isThere.value)) return { label: WORDS[props.change.kind].done, tone: '' };
  return props.change.state === 'refused' ? { label: WORDS[props.change.kind].not, tone: '' } : null;
});
</script>

<template>
  <div ref="row" class="change">
    <RouterLink v-if="isThere" class="change__line" :to="taskLink(made?.id ?? change.task!)">
      <AppIcon name="board" :size="14" />
      <span class="change__kind">Task</span>
      <span class="change__title">{{ made ? taskName(made) : title }}</span>
      <span class="change__state" :data-tone="state!.tone">{{ state!.label }}</span>
      <AppIcon name="chevron-right" :size="14" />
    </RouterLink>
    <component :is="folds ? 'details' : 'div'" v-else>
      <component :is="folds ? 'summary' : 'div'" class="change__line" :data-task="folds ? undefined : change.task">
        <AppIcon :class="{ change__fold: folds }" :name="folds ? 'chevron-right' : 'board'" :size="14" />
        <span v-if="kind" class="change__kind">{{ kind }}</span>
        <span v-if="title" class="change__title">
          <RouterLink v-if="change.task && !folds" :to="taskLink(change.task)">{{ title }}</RouterLink>
          <template v-else>{{ title }}</template>
          <span v-if="more" class="change__more">{{ ' ' }}{{ more }}</span>
        </span>
        <span v-else class="change__title change__title--why">{{ why }}</span>
        <span v-if="state" class="change__state">{{ state.label }}</span>
        <span v-else class="change__do">
          <button type="button" class="btn quiet" :class="{ danger: change.kind === 'cancel' }" :disabled="doing.busy()" @click.prevent="doing.run(false)">{{ WORDS[change.kind].does }}</button>
          <button v-if="isTask" type="button" class="btn quiet lead" :disabled="doing.busy()" @click.prevent="doing.run(true)">Start</button>
        </span>
        <span v-if="title && why" class="change__why">{{ why }}</span>
      </component>
      <div v-if="folds" class="change__text">
        <AgentText :text="change.text ?? ''" :folders="folders" />
        <RouterLink v-if="change.task && !isTask" class="link change__to" :to="taskLink(change.task)">Open task</RouterLink>
      </div>
    </component>
  </div>
</template>

<style scoped>
.change {
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
/* Several in a row are one list. */
.change:has(+ .change) {
  border-end-start-radius: 0;
  border-end-end-radius: 0;
}
.change + .change {
  margin-top: calc(-1px - var(--answer-gap));
  border-start-start-radius: 0;
  border-start-end-radius: 0;
}
.change__line {
  display: flex;
  flex-wrap: wrap;
  align-content: center;
  align-items: baseline; /* a long title has two lines, and the rest stands on the first */
  gap: 4px 8px;
  box-sizing: border-box;
  min-height: max(40px, var(--touch) + 2px);
  padding: max(3px, var(--touch) / 2 - 16px) 8px max(3px, var(--touch) / 2 - 16px) 12px;
  border-radius: inherit;
  font-size: var(--fs-base);
  color: var(--ink);
  list-style: none;
  text-decoration: none;
}
:is(a, summary).change__line {
  cursor: pointer;
}
:is(a, summary).change__line:hover {
  background: var(--bg-hover);
}
.change__line::-webkit-details-marker {
  display: none;
}
.change__line > svg {
  flex: none;
  translate: 0 2px; /* to the middle of the letters */
  color: var(--ink-3);
}
.change__kind {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.change__title {
  flex: 1 1 120px;
  min-width: 0;
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
/* On a phone two buttons have a line of their own, and what else is known has the one below the title, as in every list. */
.change__title:has(~ .change__do > .lead) {
  flex-basis: 200px;
}
.change__title > a {
  color: inherit;
  text-decoration: none;
}
/* The task is opened from anywhere on its row, but for the button. */
.change__line:has(.change__title > a) {
  position: relative;
}
.change__title > a::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
}
.change__line:has(.change__title > a:hover) {
  background: var(--bg-hover);
}
.change__more,
.change__title--why {
  font-weight: normal;
  color: var(--ink-3);
}
.change__more {
  font-size: var(--fs-sm);
}
.change__why {
  flex-basis: 100%;
  padding: 0 0 5px 22px; /* below the title, behind its mark */
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.change > details,
.change > div {
  border-radius: inherit;
}
.change__state {
  flex: none;
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.change__state[data-tone="ok"] { color: var(--ok-ink); }
.change__state[data-tone="merged"] { color: var(--purple-ink); }
.change__state[data-tone="warn"] { color: var(--warn-ink); }
.change__state[data-tone="err"] { color: var(--err-ink); }
.change__state[data-tone="run"] { color: var(--run-ink); }
.change__do {
  position: relative; /* above what opens the task */
  display: flex;
  flex: none;
  gap: 4px;
  margin-left: auto;
}
.change__fold {
  transition: rotate var(--dur-hover);
}
[open] > summary > .change__fold {
  rotate: 90deg;
}
.change__text {
  padding: 2px 14px 12px 34px;
  font-size: var(--fs-base);
  line-height: 1.55;
  color: var(--ink-2);
}
.change__to {
  display: inline-flex;
  align-items: center;
  min-height: max(24px, var(--touch));
}
@media (max-width: 860px) {
  .change__more {
    display: block;
  }
}
</style>
