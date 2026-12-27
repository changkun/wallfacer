<script setup lang="ts">
// An answer of the agent: what it did, what it says, what it cost, and what
// went wrong. While it is being written, one line says what the agent does now.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { useEditorTabsStore } from '../files/editorTabs';
import { shortModelName } from '../models/models';
import StepList from '../steps/StepList.vue';
import { cost, count, elapsed, tokens } from '../lib/format';
import { BOARD } from '../lib/links';
import type { Inside } from '../lib/paths';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import ProposedTask from './ProposedTask.vue';
import { partsOf, type Proposed } from './proposals';
import type { Answer } from './talks';
import { doing, stepsInShort, type Turn } from './turn';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

const props = defineProps<{
  turn: Turn;
  chat: string;
  /** What became of the tasks that were proposed in the chat. */
  proposed: Proposed;
  /** Set while the agent is at work on it. */
  live?: Answer;
  stopping?: boolean;
  /** The model of the chat; an answer of another one says so. */
  model: string;
  /** It was stopped; a note after it says so. */
  cut?: boolean;
  undone?: boolean;
  canUndo?: boolean;
  canRetry?: boolean;
  busy?: boolean;
}>();
const emit = defineEmits<{ undo: []; retry: [] }>();

const workspace = useOpenWorkspaceStore();
const router = useRouter();
const editor = useEditorTabsStore();
const now = useNow();

const line = computed(() => {
  if (!props.live) return stepsInShort(props.turn.steps);
  if (props.stopping) return 'Stopping';
  return doing(props.turn, 'Starting the agent');
});
const time = computed(() => {
  const at = props.live && !props.stopping ? elapsed(props.live.stepSince, null, now.value) : '';
  return at === '0ms' ? '' : at;
});

const parts = computed(() => partsOf(props.turn.answer, !!props.live));

const problem = computed(() => {
  const { failure } = props.turn;
  if (!failure) return null;
  return { text: failure.text || 'The agent stopped with an error.', detail: failure.detail, settings: failure.notStarted || /credential|log ?in|api key|auth/i.test(failure.text) };
});

const otherModel = computed(() => {
  const label = shortModelName(props.turn.model);
  return label && label !== shortModelName(props.model) ? label : '';
});
const used = computed(() => {
  const u = props.turn.usage;
  if (!u) return null;
  return {
    short: `${tokens(u.input)} in, ${tokens(u.output)} out${u.cacheRead ? `, ${tokens(u.cacheRead)} from the cache` : ''}`,
    long: [`${count(u.input)} new input tokens`, `${count(u.cacheRead)} input tokens from the cache`, `${count(u.cacheWrite)} written to the cache`,
      `${count(u.output)} output tokens, thinking included`, cost(u.cost)].join('\n'),
    cost: cost(u.cost),
  };
});

function openFile(file: Inside, line?: number) {
  editor.openFile(file.folder, file.path, { line });
  void router.push(BOARD);
}
</script>

<template>
  <article class="answer" :class="{ 'answer--undone': undone }" aria-label="Answer">
    <details v-if="turn.steps.length" class="answer__work" :open="!!live || cut">
      <summary>
        <AppIcon v-if="live" name="spinner" :size="13" /><AppIcon v-else class="answer__fold" name="chevron-right" :size="13" />
        <span role="status">{{ line }}</span><span v-if="time" class="answer__time">{{ time }}</span>
      </summary>
      <StepList opens :rows="turn.steps" :folders="workspace.folders" @open="openFile" />
    </details>
    <p v-else-if="live" class="answer__line"><AppIcon name="spinner" :size="13" /> <span role="status">{{ line }}</span><span v-if="time" class="answer__time">{{ time }}</span></p>

    <template v-for="(part, i) in parts" :key="i">
      <MarkdownText v-if="part.kind === 'text'" class="answer__text" :text="part.text" :folders="workspace.folders" @open="openFile" />
      <ProposedTask v-else-if="part.kind === 'task'" :chat="chat" :task="part.task" :made="proposed.made.value.get(part.task.id)" :known="!!proposed.loading.data.value" :folders="workspace.folders" @open="openFile" />
      <p v-else class="answer__line"><AppIcon name="spinner" :size="13" /> Writing a task…</p>
    </template>
    <p v-if="!turn.answer && !live && !problem && !cut" class="answer__line">The agent ended without an answer.</p>

    <div v-if="problem" class="answer__problem" role="alert">
      <AppIcon name="alert" />
      <div class="answer__why">
        {{ problem.text }}
        <code v-if="problem.detail">{{ problem.detail }}</code>
      </div>
      <RouterLink v-if="problem.settings" class="btn quiet" :to="{ path: '/settings', query: { tab: 'models' } }">Model settings</RouterLink>
      <button v-if="canRetry" type="button" class="btn quiet" @click="emit('retry')">Try again</button>
    </div>

    <footer v-if="used || otherModel || undone || canUndo" class="answer__foot">
      <span v-if="otherModel" :title="turn.model">{{ otherModel }}</span>
      <span v-if="used" :title="used.long">{{ used.short }}</span>
      <span v-if="used" :title="used.long">{{ used.cost }}</span>
      <span v-if="undone">Changes undone</span>
      <button v-else-if="canUndo" type="button" class="btn quiet" title="Take back what this answer changed" :disabled="busy" @click="emit('undo')">Undo the changes</button>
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
  cursor: pointer;
}
.answer__work > summary::-webkit-details-marker {
  display: none;
}
.answer__work > summary:hover {
  color: var(--ink);
}
.answer__work > summary > [role="status"],
.answer__line > [role="status"] {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.answer__time {
  flex: none;
  font-variant-numeric: tabular-nums;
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
  font-size: var(--fs-md);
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
