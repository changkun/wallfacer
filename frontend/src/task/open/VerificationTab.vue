<script setup lang="ts">
// Whether the result holds: what a test agent found, and what a review found.
import { computed } from 'vue';
import type { Task, TaskEvent } from '../../api/types';
import { ago, dateTime, plural } from '../../lib/format';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { TASK_ACTIONS, actionsFor, useTaskActions } from '../actions';
import { sinceTest } from '../notes';
import { answersOf } from './events';
import OpenSection from './OpenSection.vue';
import ReviewDebate from './ReviewDebate.vue';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();
const actions = useTaskActions();
const now = useNow();

const answers = computed(() => answersOf(props.events).filter((a) => a.test).reverse());
const verdict = computed(() => {
  if (props.task.is_test_run && props.task.status === 'in_progress') return { pill: 'Running', tone: 'run', text: 'An agent is testing the result.' };
  const since = sinceTest(props.task);
  switch (props.task.last_test_result) {
    case 'pass': return { pill: 'Passed', tone: 'ok', text: since ? `${plural(since, 'other change')} came in after the test.` : '' };
    case 'fail': return { pill: 'Failed', tone: 'err', text: '' };
    case 'unknown': return { pill: 'No verdict', tone: 'warn', text: 'The test ended without a verdict, so it says nothing about the result.' };
    default: return null;
  }
});
</script>

<template>
  <OpenSection title="Test" note="An agent checks the result">
    <template #tools>
      <span v-if="verdict" class="pill" :class="`pill-${verdict.tone}`">{{ verdict.pill }}</span>
      <button v-if="actionsFor(task).includes('test')" type="button" class="btn quiet" :title="TASK_ACTIONS.test.title" :disabled="actions.busy(task)" @click="actions.run(task, 'test')">
        <AppIcon name="test" :size="12" /> {{ verdict ? 'Test again' : 'Test' }}
      </button>
    </template>
    <p v-if="!verdict && !answers.length" class="verification__quiet">The result has not been tested.</p>
    <p v-if="verdict?.text" class="verification__quiet">{{ verdict.text }}</p>
    <p v-if="task.criteria" class="verification__quiet">What it checks: {{ task.criteria }}</p>
    <p v-if="task.test_fail_count" class="verification__quiet">{{ plural(task.test_fail_count, 'test') }} in a row failed.</p>
    <details v-for="(a, i) in answers" :key="a.id" class="card verification__report" :open="i === 0 ? true : undefined">
      <summary>
        <AppIcon name="chevron-right" :size="12" /> <span>{{ i === 0 ? 'Last report' : 'Earlier report' }}</span>
        <time :title="dateTime(a.at, now)">{{ ago(a.at, now) }}</time>
      </summary>
      <div><MarkdownText :text="a.text" /></div>
    </details>
  </OpenSection>
  <ReviewDebate :task="task" />
</template>

<style scoped>
.verification__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.verification__report > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 14px;
  font-weight: var(--fw-medium);
  list-style: none;
  cursor: pointer;
}
.verification__report > summary::-webkit-details-marker {
  display: none;
}
.verification__report > summary > svg {
  color: var(--ink-4);
}
.verification__report[open] > summary > svg {
  rotate: 90deg;
}
.verification__report time {
  font-size: var(--fs-sm);
  font-weight: 400;
  color: var(--ink-3);
}
.verification__report > div {
  padding: 10px 16px 14px;
  border-top: 1px solid var(--rule);
}
</style>
