<script setup lang="ts">
// What the task changed, with the comments on its lines and what the agent answers.
import { computed, ref } from 'vue';
import { api } from '../../api/client';
import type { Task, TaskDiff } from '../../api/types';
import CommentCard from '../../comments/CommentCard.vue';
import LostComments from '../../comments/LostComments.vue';
import { unsent, useThreadStore, type Thread } from '../../comments/threads';
import { plural } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import { TASK_ACTIONS, actionsFor, useTaskActions } from '../actions';
import { takesMessages } from '../messages';
import { commentOn, fileKey, parseDiff, placeIn, placeOf, type DiffFile, type DiffLine } from './diff';
import DiffFileView from './DiffFileView.vue';
import LineField from './LineField.vue';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { aboutTask, useReplyStore } from './reply';
import ReplyForm from './ReplyForm.vue';
import TaskCommits from './TaskCommits.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task; /** The comment to show. */ target?: string }>();
const emit = defineEmits<{ goto: [comment: string] }>();

const actions = useTaskActions();
const replies = useReplyStore();
const threads = useThreadStore();
const about = aboutTask(props.task.id);
// A comment is where its lines are, so both are loaded together.
const diff = keepFresh(
  useResource(async (signal) => {
    const [changes] = await Promise.all([api<TaskDiff>('GET', inWorkspace(`/tasks/${props.task.id}/diff`), undefined, signal), threads.load(about)]);
    return changes;
  }, { reloadOn: [() => props.task.updated_at] }),
  () => isWorking(props.task),
);
const text = computed(() => diff.data.value?.diff ?? '');
const files = computed(() => parseDiff(text.value));
const repositories = computed(() => [...new Set(files.value.map((f) => f.repository))]);
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);
const note = computed(() => (files.value.length ? `${plural(files.value.length, 'file')}, ${plural(sum('adds'), 'line')} added, ${sum('dels')} removed` : ''));

const behind = computed(() => Object.entries(diff.data.value?.behind_counts ?? {}).filter(([, n]) => n > 0));
const behindText = computed(() => (behind.value.length === 1
  ? `${plural(behind.value[0][1], 'commit')} behind the base branch`
  : `Behind the base branch: ${behind.value.map(([name, n]) => `${name} by ${plural(n, 'commit')}`).join(', ')}`));

// Comments are for an agent that will still work on the task.
const open = computed(() => props.task.status !== 'backlog' && takesMessages(props.task));
// What landed before is on the branch, and no part of the changes below.
const landedBefore = computed(() => (props.task.merges?.length ?? 0) > (props.task.status === 'done' ? 1 : 0));
const form = ref<HTMLElement | null>(null);

const all = computed(() => threads.of(about).map((thread) => ({ thread, at: placeIn(files.value, thread) })));
const placed = computed(() => {
  const at = new Map<string, Thread[]>();
  for (const c of all.value) if (c.at) at.set(c.at, [...at.get(c.at) ?? [], c.thread]);
  return at;
});
const lines = computed(() => new Set(files.value.flatMap((f) => f.lines.filter((l) => l.newLine || l.oldLine).map((l) => placeOf(f, l)))));
const drafts = computed(() => new Map(replies.of(props.task.id).comments.map((c) => [c.at, c])));
const below = computed(() => new Set([...placed.value.keys(), ...drafts.value.keys()]));
const lost = computed(() => [
  ...all.value.filter((c) => !c.at).map(({ thread }) => ({ id: thread.id, path: thread.path, lines: thread.lines, resolved: thread.state === 'resolved', thread, draft: null })),
  ...[...drafts.value.values()].filter((d) => !lines.value.has(d.at)).map((draft) => ({ id: draft.at, path: draft.path, lines: draft.code, resolved: false, thread: null, draft })),
]);
const toSend = computed(() => unsent(threads.of(about)).length + replies.written(props.task.id).length);
const shown = computed(() => all.value.find((c) => c.thread.id === props.target)?.at || props.target);

/** The line whose field the person has just opened. */
const writing = ref('');
function comment(file: DiffFile, line: DiffLine) {
  writing.value = placeOf(file, line);
  if (!drafts.value.has(writing.value)) replies.comment(props.task.id, commentOn(file, line, ''));
}
</script>

<template>
  <div v-if="behind.length && actionsFor(task).includes('sync')" class="changes__behind">
    <AppIcon name="warning" /> <span>{{ behindText }}</span>
    <button type="button" class="btn quiet" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')"><AppIcon name="refresh" :size="12" /> Sync</button>
  </div>
  <TaskCommits :task="task" />
  <OpenSection :title="landedBefore ? 'Changed since it last landed' : 'Changed files'" :note="note">
    <template #tools>
      <button v-if="toSend" type="button" class="btn quiet" @click="form?.scrollIntoView({ block: 'center' })">{{ plural(toSend, 'comment') }} to send</button>
    </template>
    <LoadState :of="diff" failed="The changes could not be loaded." :is-empty="() => !files.length">
      <template #empty><p class="changes__quiet">{{ isWorking(task) ? 'The agent has not changed anything yet.' : 'The task has not changed any file.' }}</p></template>
      <template #default>
        <LostComments v-if="lost.length" :of="lost" :target="target">
          <template #default="{ of }">
            <CommentCard v-if="of.thread" :about="about" :thread="of.thread" :closed="!open" />
            <LineField v-else :task="task.id" :draft="of.draft" />
          </template>
        </LostComments>
        <template v-for="name in repositories" :key="name">
          <h4 v-if="repositories.length > 1">{{ name }}</h4>
          <DiffFileView
            v-for="f in files.filter((o) => o.repository === name)" :key="fileKey(f)" :file="f" :target="shown" :below="below" :commentable="open"
            @comment="comment(f, $event)"
          >
            <template #below="{ at }">
              <CommentCard v-for="t in placed.get(at)" :key="t.id" :about="about" :thread="t" :closed="!open" />
              <LineField v-if="drafts.get(at)" :task="task.id" :draft="drafts.get(at)!" :focus="writing === at" />
            </template>
          </DiffFileView>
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
