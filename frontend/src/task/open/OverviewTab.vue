<script setup lang="ts">
// What the task is about, what came out, and whether it holds. Until the agent has stopped, what
// was asked comes first.
import { computed, ref } from 'vue';
import { aloneIn } from '../../agents/definitions';
import type { TaskEvent, TaskRecord, TurnUsageRecord } from '../../api/types';
import AgentText from '../../files/AgentText.vue';
import { ago, plural } from '../../lib/format';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import FileList from '../../ui/FileList.vue';
import CopyButton from '../../ui/CopyButton.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { filesHere } from '../../team/here';
import TeamNews from '../../team/TeamNews.vue';
import { useTeamStore } from '../../team/team';
import { entriesOf, resultOf } from './events';
import OpenSection from './OpenSection.vue';
import TaskChecks from './TaskChecks.vue';
import TaskRemarks from './TaskRemarks.vue';
import TaskWorkflow from './TaskWorkflow.vue';

const props = defineProps<{ task: TaskRecord; events: TaskEvent[]; usage: TurnUsageRecord[] }>();
/** A message is in the field for the agent. */
const emit = defineEmits<{ write: [] }>();

const now = useNow();
const team = useTeamStore();
const raw = ref(false);

// With one that somebody else has now, the others are told on the board of the team.
const talks = computed(() => (props.task.shared ? !!team.board && !props.task.shared.left : !!props.task.remarks?.length));
const spoken = computed(() => talks.value && !!props.task.remarks?.length);

/** Why it has failed stands above the title, and here what the agent or the system said. */
const problem = computed(() => (props.task.status === 'failed' ? entriesOf(props.events).findLast((e) => e.tone === 'err' && e.body)?.body ?? '' : ''));
// The answer of a test belongs to the checks, and one that is the error is shown above.
const result = computed(() => {
  const last = resultOf(props.events, props.task.steps);
  if (last) return last.text === problem.value ? null : last;
  return props.task.result ? { text: props.task.result, at: '', cut: false } : null;
});
const ahead = computed(() => props.task.status === 'backlog' || props.task.status === 'in_progress');
const parts = computed(() => (ahead.value ? ['prompt', 'checks'] : ['result', 'checks', 'prompt']));

// One agent alone needs no drawing.
const severalWork = computed(() => !!props.task.flow_id && !aloneIn(props.task.flow_id) && !!props.task.steps?.length);
const earlier = computed(() => [...props.task.prompt_history ?? []].reverse());
</script>

<template>
  <div class="overview">
    <TaskWorkflow v-if="severalWork" :task="task" :usage="usage" />
    <TeamNews v-if="task.shared" :task="task" />
    <TaskRemarks v-if="spoken" :task="task" @pass="emit('write')" />
    <pre v-if="problem" class="overview__problem">{{ problem }}</pre>

    <template v-for="part in parts" :key="part">
      <OpenSection v-if="part === 'result' && result" title="Result" :note="result.at ? ago(result.at, now) : ''">
        <template #tools><CopyButton :text="result.text" label="Copy result" word /></template>
        <p v-if="result.cut" class="overview__quiet">The answer is incomplete.</p>
        <AgentText class="overview__result" :text="result.text" />
      </OpenSection>

      <TaskChecks v-else-if="part === 'checks'" :task="task" :events="events" />

      <OpenSection v-else-if="part === 'prompt'" title="Prompt">
        <template #tools>
          <button type="button" class="btn quiet" :aria-pressed="raw" @click="raw = !raw">{{ raw ? 'Formatted' : 'Raw' }}</button>
          <CopyButton :text="task.prompt" label="Copy prompt" word />
        </template>
        <pre v-if="raw" class="overview__raw">{{ task.prompt }}</pre>
        <MarkdownText v-else :text="task.prompt" />
        <FileList label="Attachments" :files="filesHere(task)" />
        <details v-if="earlier.length" class="overview__earlier">
          <summary><AppIcon name="chevron-right" :size="11" /> {{ plural(earlier.length, 'earlier version') }}</summary>
          <MarkdownText v-for="(p, i) in earlier" :key="earlier.length - i" :text="p" />
        </details>
      </OpenSection>
    </template>

    <TaskRemarks v-if="talks && !spoken" :task="task" @pass="emit('write')" />
  </div>
</template>

<style scoped>
.overview {
  display: flex;
  flex-direction: column;
  gap: 26px;
}
.overview__raw,
.overview__problem {
  margin: 0;
  font: 12px / 1.55 var(--font-mono);
  letter-spacing: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.overview__problem {
  max-height: 200px;
  padding: 10px 14px;
  overflow-y: auto;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.overview__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.overview__earlier > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  width: fit-content;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
.overview__earlier > summary::-webkit-details-marker {
  display: none;
}
.overview__earlier > summary:hover {
  color: var(--ink);
}
.overview__earlier[open] > summary > svg {
  rotate: 90deg;
}
.overview__earlier > :not(summary) {
  padding: 12px 0 12px 17px;
}
.overview__earlier > :not(summary) + :not(summary) {
  border-top: 1px solid var(--rule);
}
</style>
