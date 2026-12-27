<script setup lang="ts">
// What the task changed, with comments on its lines that go to the agent.
import { computed, ref } from 'vue';
import { api } from '../../api/client';
import type { Task, TaskDiff } from '../../api/types';
import { plural } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import { TASK_ACTIONS, actionsFor, useTaskActions } from '../actions';
import { takesMessages } from '../messages';
import { fileKey, parseDiff, type LineComment } from './diff';
import DiffFileView from './DiffFileView.vue';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { useReplyStore } from './reply';
import ReplyForm from './ReplyForm.vue';
import TaskCommits from './TaskCommits.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task; target?: string }>();
const emit = defineEmits<{ goto: [comment: LineComment] }>();

const actions = useTaskActions();
const replies = useReplyStore();
const diff = keepFresh(
  useResource((signal) => api<TaskDiff>('GET', inWorkspace(`/tasks/${props.task.id}/diff`), undefined, signal), { reloadOn: [() => props.task.updated_at] }),
  () => isWorking(props.task),
);
const text = computed(() => diff.data.value?.diff ?? '');
const files = computed(() => parseDiff(text.value));
const repositories = computed(() => [...new Set(files.value.map((f) => f.repository))]);
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);
const note = computed(() => (files.value.length ? `${plural(files.value.length, 'file')}, ${plural(sum('adds'), 'line')} added, ${sum('dels')} removed` : ''));

const behind = computed(() => Object.entries(diff.data.value?.behind_counts ?? {}).filter(([, n]) => n > 0));
const behindText = computed(() => (behind.value.length === 1
  ? `The working copy is ${plural(behind.value[0][1], 'commit')} behind its base branch.`
  : `The working copies are behind their base branches: ${behind.value.map(([name, n]) => `${name} by ${plural(n, 'commit')}`).join(', ')}.`));

// Comments are for an agent that will still work on the task.
const open = computed(() => props.task.status !== 'backlog' && takesMessages(props.task));
// What landed before is on the branch, and no part of the changes below.
const landedBefore = computed(() => (props.task.merges?.length ?? 0) > (props.task.status === 'done' ? 1 : 0));
const form = ref<HTMLElement | null>(null);
const comments = computed(() => replies.of(props.task.id).comments);
</script>

<template>
  <div v-if="behind.length && actionsFor(task).includes('sync')" class="changes__behind">
    <AppIcon name="warning" /> <span>{{ behindText }}</span>
    <button type="button" class="btn quiet" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')"><AppIcon name="refresh" :size="12" /> Sync</button>
  </div>
  <TaskCommits :task="task" />
  <OpenSection :title="landedBefore ? 'Changed since it last landed' : 'Changed files'" :note="note">
    <template #tools>
      <button v-if="comments.length" type="button" class="btn quiet" @click="form?.scrollIntoView({ block: 'center' })">{{ plural(comments.length, 'comment') }} to send</button>
    </template>
    <LoadState :of="diff" failed="The changes could not be loaded." :is-empty="() => !files.length">
      <template #empty><p class="changes__quiet">{{ isWorking(task) ? 'The agent has not changed anything yet.' : 'The task has not changed any file.' }}</p></template>
      <template #default>
        <p v-if="open" class="changes__quiet">Press the number of a line to comment on it. The comments go to the agent together with your message.</p>
        <template v-for="name in repositories" :key="name">
          <h4 v-if="repositories.length > 1">{{ name }}</h4>
          <DiffFileView
            v-for="f in files.filter((o) => o.repository === name)" :key="fileKey(f)" :file="f" :target="target"
            :comments="open ? comments : undefined" note="Goes with your next message." @comment="replies.comment(task.id, $event)" @remove="replies.remove(task.id, $event)"
          />
        </template>
      </template>
    </LoadState>
  </OpenSection>
  <div v-if="open || replies.of(task.id).at" ref="form">
    <OpenSection title="Message"><ReplyForm :task="task" @goto="emit('goto', $event)" /></OpenSection>
  </div>
</template>

<style scoped>
.changes__behind {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  border: 1px solid color-mix(in srgb, var(--warn) 30%, transparent);
  border-radius: var(--r-lg);
  background: var(--tint-amber);
}
.changes__behind > svg {
  color: var(--warn-ink);
}
.changes__behind > span {
  flex: 1;
}
.changes__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
h4 {
  margin: 6px 0 0;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
</style>
