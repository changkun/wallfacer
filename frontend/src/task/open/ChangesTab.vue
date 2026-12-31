<script setup lang="ts">
// What the task changed, with the comments on its lines and what the agent answers. What others
// wrote about its pull request on GitHub is there too.
// On a phone the commits come after the files.
import { computed, ref } from 'vue';
import type { Task } from '../../api/types';
import CommentCard from '../../comments/CommentCard.vue';
import LostComments from '../../comments/LostComments.vue';
import { useThreadStore, type Thread } from '../../comments/threads';
import { t, tn } from '../../i18n';
import { pullsOf } from '../../landing/pulls';
import { basename } from '../../lib/paths';
import { PHONE, useMedia } from '../../lib/useSize';
import PullTalk from '../../shipping/PullTalk.vue';
import PullThread from '../../shipping/PullThread.vue';
import { usePullTalk } from '../../shipping/pullTalk';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import { TASK_ACTIONS, useTaskActions } from '../actions';
import { takesMessages } from '../messages';
import { commentOn, fileKey, parseDiff, placeIn, placeOf, type DiffFile, type DiffLine } from './diff';
import DiffFileView from './DiffFileView.vue';
import LineField from './LineField.vue';
import { isWorking } from '../../lib/taskStatus';
import OpenSection from './OpenSection.vue';
import { aboutTask, useReplyStore } from './reply';
import TaskCommits from './TaskCommits.vue';
import { call } from '../../stores/call';

const props = defineProps<{ task: Task; /** The comment to show. */ target?: string }>();

const phone = useMedia(PHONE);
const actions = useTaskActions();
const replies = useReplyStore();
const threads = useThreadStore();
const about = aboutTask(props.task.id);
// A comment is where its lines are, so both are loaded together.
const diff = keepFresh(
  useResource(async (signal) => {
    const [changes] = await Promise.all([call('GET /tasks/{id}/diff', { id: props.task.id, signal }), threads.load(about)]);
    return changes;
  }, { reloadOn: [() => props.task.updated_at] }),
  () => isWorking(props.task),
);
const text = computed(() => diff.data.value?.diff ?? '');
const files = computed(() => parseDiff(text.value));
const repositories = computed(() => [...new Set(files.value.map((f) => f.repository))]);
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);
const note = computed(() => (files.value.length ? tn(sum('adds'), '{1}, {0} line added, {2} removed', '{1}, {0} lines added, {2} removed', tn(files.value.length, '{0} file', '{0} files'), sum('dels')) : ''));

const behind = computed(() => Object.entries(diff.data.value?.behind_counts ?? {}).filter(([, n]) => n > 0));
const behindText = computed(() => (behind.value.length === 1
  ? tn(behind.value[0][1], '{0} commit behind the base branch', '{0} commits behind the base branch')
  : t('Behind the base branch: {0}', behind.value.map(([name, n]) => tn(n, '{1} by {0} commit', '{1} by {0} commits', name)).join(t(', ')))));

// Comments are for an agent that will still work on the task.
const open = computed(() => props.task.status !== 'backlog' && takesMessages(props.task));
// What landed before is on the branch, and no part of the changes below.
const landedBefore = computed(() => (props.task.merges?.length ?? 0) > (props.task.status === 'done' ? 1 : 0));

const all = computed(() => threads.of(about).map((thread) => ({ thread, at: placeIn(files.value, thread) })));
const placed = computed(() => {
  const at = new Map<string, Thread[]>();
  for (const c of all.value) if (c.at) at.set(c.at, [...at.get(c.at) ?? [], c.thread]);
  return at;
});
const lines = computed(() => new Set(files.value.flatMap((f) => f.lines.filter((l) => l.newLine || l.oldLine).map((l) => placeOf(f, l)))));
const drafts = computed(() => new Map(replies.of(props.task.id).comments.map((c) => [c.at, c])));

// A part of the changes is called after the folder of its repository.
const pulls = computed(() => pullsOf(props.task).filter((p) => p.state === 'open').map(({ folder, number }) => ({ folder, number, repository: basename(folder) })));
const onGitHub = usePullTalk(() => pulls.value, () => files.value);
const talkNote = computed(() => (pulls.value.length > 1 ? '' : pulls.value.map((p) => `#${p.number}`).join('')));

const below = computed(() => new Set([...placed.value.keys(), ...onGitHub.placed.value.keys(), ...drafts.value.keys()]));
const lost = computed(() => [
  ...all.value.filter((c) => !c.at).map(({ thread }) => ({ id: thread.id, path: thread.path, lines: thread.lines, resolved: thread.state === 'resolved', thread, draft: null })),
  ...[...drafts.value.values()].filter((d) => !lines.value.has(d.at)).map((draft) => ({ id: draft.at, path: draft.path, lines: draft.code, resolved: false, thread: null, draft })),
]);
const shown = computed(() => all.value.find((c) => c.thread.id === props.target)?.at || props.target);

/** The line whose field the person has just opened. */
const writing = ref('');
function comment(file: DiffFile, line: DiffLine) {
  writing.value = placeOf(file, line);
  if (!drafts.value.has(writing.value)) replies.comment(props.task.id, commentOn(file, line, ''));
}
</script>

<template>
  <div v-if="behind.length && actions.offered(task).includes('sync')" class="changes__behind">
    <AppIcon name="warning" /> <span>{{ behindText }}</span>
    <button type="button" class="btn quiet at-end" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')">Sync</button>
  </div>
  <TaskCommits v-if="!phone" :task="task" />
  <OpenSection v-if="pulls.length && diff.data.value && (onGitHub.all.error.value || onGitHub.beside.value.length)" :title="t('Pull request')" :note="talkNote">
    <LoadState :of="onGitHub.all" failed="The comments on GitHub could not be loaded.">
      <template #default>
        <template v-for="{ pull, said } in onGitHub.beside.value" :key="`${pull.folder} ${pull.number}`">
          <h4 v-if="pulls.length > 1" class="changes__repository">{{ pull.repository }} #{{ pull.number }}</h4>
          <PullTalk :folder="pull.folder" :number="pull.number" :said="said" @posted="onGitHub.all.reload()" />
        </template>
      </template>
    </LoadState>
  </OpenSection>
  <OpenSection :title="landedBefore ? t('Unmerged') : t('Files')" :note="note">
    <LoadState :of="diff" failed="The changes could not be loaded." :is-empty="() => !files.length">
      <template #empty><p class="changes__quiet">{{ isWorking(task) ? t('No changes yet.') : t('No changes.') }}</p></template>
      <template #default>
        <template v-for="part in phone ? ['files', 'lost'] : ['lost', 'files']" :key="part">
          <LostComments v-if="part === 'lost' && lost.length" :of="lost" :target="target">
            <template #default="{ of }">
              <CommentCard v-if="of.thread" :about="about" :thread="of.thread" :closed="!open" />
              <LineField v-else :task="task.id" :draft="of.draft" />
            </template>
          </LostComments>
          <template v-for="name in part === 'files' ? repositories : []" :key="name">
            <h4 v-if="repositories.length > 1">{{ name }}</h4>
            <DiffFileView
              v-for="f in files.filter((o) => o.repository === name)" :key="fileKey(f)" :file="f" :several="files.length > 1" :target="shown" :below="below" :commentable="open"
              @comment="comment(f, $event)"
            >
              <template #below="{ at }">
                <PullThread v-for="talk in onGitHub.placed.value.get(at)" :key="talk.comment.thread" :talk="talk" @posted="onGitHub.all.reload()" />
                <CommentCard v-for="t in placed.get(at)" :key="t.id" :about="about" :thread="t" :closed="!open" />
                <LineField v-if="drafts.get(at)" :task="task.id" :draft="drafts.get(at)!" :focus="writing === at" />
              </template>
            </DiffFileView>
          </template>
        </template>
      </template>
    </LoadState>
  </OpenSection>
  <TaskCommits v-if="phone" :task="task" />
</template>

<style scoped>
.changes__behind {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control);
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
