<script setup lang="ts">
// An answer of the agent: what it did, what it says, what it cost, and what
// went wrong. While it is being written, the last line says what the agent does now.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import AgentText from '../files/AgentText.vue';
import { shortModelName } from '../models/models';
import { linesOf } from '../steps/lines';
import StepList from '../steps/StepList.vue';
import { stepsInShort } from '../steps/words';
import WorkLine from '../steps/WorkLine.vue';
import { cost, count } from '../lib/format';
import { fileLink } from '../lib/links';
import type { Inside } from '../lib/paths';
import type { ChatChange } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import ProposedTask from './ProposedTask.vue';
import { partsOf, partsSoFar, type Proposed } from './proposals';
import type { Answer } from './talks';
import type { Turn } from './turn';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

const props = defineProps<{
  turn: Turn;
  chat: string;
  /** The text of the answer as the server has it, and what it asks for there. */
  content?: string;
  changes?: ChatChange[];
  /** What became of the tasks that were proposed in the chat. */
  proposed: Proposed;
  /** Set while the agent is at work on it. */
  live?: Answer;
  stopping?: boolean;
  /** The model of the chat; an answer of another one says so. */
  model: string;
  /** A note comes after it. Without an answer, that is why there is none, such as that it was stopped. */
  cut?: boolean;
  undone?: boolean;
  canUndo?: boolean;
  canRetry?: boolean;
  busy?: boolean;
}>();
const emit = defineEmits<{ undo: []; retry: [] }>();

const workspace = useOpenWorkspaceStore();
const router = useRouter();

const now = computed(() => (props.stopping ? { what: 'Stopping' } : { since: props.live?.since, ...props.turn.now }));

/** The steps are drawn when somebody looks at them: a long chat has some ten thousand. */
const unfolded = ref(false);
/** While they come they are not folded away, only what lies between two sentences. */
const open = computed(() => !!props.live || (!!props.cut && !props.turn.answer));
const lines = computed(() => linesOf(props.turn.steps, { now: props.live && props.turn.now.row, fold: open.value || 'several' }));

const parts = computed(() => (props.turn.answer && props.content && props.changes?.length ? partsOf(props.content, props.changes) : partsSoFar(props.turn.answer)));

const problem = computed(() => {
  const { failure } = props.turn;
  if (!failure) return null;
  return { text: failure.text || 'The agent stopped with an error.', detail: failure.detail, settings: failure.notStarted || /credential|log ?in|api key|auth/i.test(failure.text) };
});

const otherModel = computed(() => {
  const label = shortModelName(props.turn.model);
  return label && label !== shortModelName(props.model) ? label : '';
});
/** For a tooltip. What the chat has used is in its header. */
const used = computed(() => {
  const u = props.turn.usage;
  return u ? [`${count(u.input)} input tokens`, `${count(u.cacheRead)} cached input tokens`, `${count(u.cacheWrite)} written to the cache`,
    `${count(u.output)} output tokens${u.thought ? `, ${count(u.thought)} of them for thinking` : ', thinking included'}`, cost(u.cost)].join('\n') : undefined;
});

const openFile = (file: Inside) => router.push(fileLink(file.path));
</script>

<template>
  <article class="answer" :class="{ 'answer--undone': undone }" aria-label="Answer">
    <StepList v-if="open && lines.length" opens :lines="lines" :folders="workspace.folders" @open="openFile" />
    <details v-else-if="!open && turn.steps.length" class="answer__work" @toggle="unfolded ||= ($event.target as HTMLDetailsElement).open">
      <summary :title="used"><AppIcon class="answer__fold" name="chevron-right" :size="14" /><span>{{ stepsInShort(turn.steps) }}</span></summary>
      <StepList v-if="unfolded" opens :lines="lines" :folders="workspace.folders" @open="openFile" />
    </details>

    <template v-for="(part, i) in parts" :key="i">
      <AgentText v-if="part.kind === 'text'" class="answer__text" :text="part.text" :folders="workspace.folders" />
      <ProposedTask v-else-if="part.kind === 'task'" :chat="chat" :task="part.task" :made="proposed.made.value.get(part.task.id)" :known="!!proposed.loading.data.value" :folders="workspace.folders" />
      <p v-else class="answer__line"><AppIcon name="spinner" :size="13" /> Writing changes…</p>
    </template>
    <WorkLine v-if="live" :now="now" :used="turn.used" :folders="workspace.folders" />
    <p v-if="!turn.answer && !live && !problem && !cut" class="answer__line">No answer from the agent.</p>

    <div v-if="problem" class="answer__problem" role="alert">
      <AppIcon name="alert" />
      <div class="answer__why">
        {{ problem.text }}
        <code v-if="problem.detail">{{ problem.detail }}</code>
      </div>
      <RouterLink v-if="problem.settings" class="btn quiet" :to="{ path: '/settings', query: { tab: 'models' } }">Settings</RouterLink>
      <button v-if="canRetry" type="button" class="btn quiet" @click="emit('retry')">Retry</button>
    </div>

    <footer v-if="otherModel || undone || canUndo" class="answer__foot">
      <span v-if="otherModel" :title="turn.model">{{ otherModel }}</span>
      <span v-if="undone">Changes undone</span>
      <button v-else-if="canUndo" type="button" class="btn quiet" :disabled="busy" @click="emit('undo')">Undo</button>
    </footer>
  </article>
</template>

<style scoped>
.answer {
  --answer-gap: 8px;
  display: flex;
  flex-direction: column;
  gap: var(--answer-gap);
  min-width: 0;
}
.answer--undone > .answer__text {
  opacity: 0.6;
}
.answer__work > summary,
.answer__line {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
  list-style: none;
}
.answer__work > summary {
  min-height: var(--touch);
  cursor: pointer;
}
.answer__work > summary::-webkit-details-marker {
  display: none;
}
.answer__work > summary:hover {
  color: var(--ink);
}
.answer__work > summary > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.answer__fold {
  transition: rotate var(--dur-hover);
}
[open] > summary > .answer__fold {
  rotate: 90deg;
}
.answer__work > :deep(.steps) {
  padding: 6px 0 2px 21px;
}
.answer__text {
  font-size: var(--talk-size, var(--fs-base));
  line-height: 1.6;
}
.answer__problem {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 10px;
  padding: 10px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
.answer__problem > svg {
  color: var(--err);
}
.answer__why {
  flex: 1 1 200px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.answer__why > code {
  display: block;
  margin-top: 2px;
  font: 11.5px / 1.5 var(--font-mono);
  color: var(--ink-2);
}
/* Where there is no room beside the text, the first button begins the line below it. */
@media (max-width: 600px) {
  .answer__why + .btn {
    margin-left: calc(-1 * var(--beside));
  }
}
.answer__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
</style>
