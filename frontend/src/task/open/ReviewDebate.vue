<script setup lang="ts">
// The review of the task's work: critics look for problems, a proposer defends
// it, and what still stands at the end is the outcome.
import { computed } from 'vue';
import { api, ApiError } from '../../api/client';
import type { ReviewTranscript, Task } from '../../api/types';
import { cost, count, duration, plural, time } from '../../lib/format';
import { HARNESS, labelOf } from '../../lib/labels';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { useResource } from '../../ui/resource';
import { TASK_ACTIONS, actionsFor, useTaskActions } from '../actions';
import { isWorking, keepFresh } from './live';
import OpenSection from './OpenSection.vue';

const props = defineProps<{ task: Task }>();
const actions = useTaskActions();

const debate = keepFresh(useResource(async (signal) => {
  try {
    return await api<ReviewTranscript>('GET', `/api/tasks/${props.task.id}/review/transcript`, undefined, signal);
  } catch (e) {
    // There has been no review, or its record went with the working copy.
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}, { reloadOn: [() => props.task.updated_at] }), () => !isWorking(props.task) && props.task.status === 'waiting');

const running = computed(() => !!debate.data.value?.running);
const verdict = computed(() => {
  const { review_outcome: outcome, review_unresolved: open, review_reason: why, review_headline: headline } = props.task;
  if (running.value) return { text: 'The review is running.', more: '', pill: ['Running', 'run'] };
  switch (outcome) {
    case 'clean': return { text: 'The critics found no problem that stands.', more: '', pill: ['Nothing found', 'ok'] };
    case 'attacks': return { text: `${plural(open ?? 0, 'problem')} still ${open === 1 ? 'stands' : 'stand'}.`, more: headline ?? '', pill: [plural(open ?? 0, 'problem'), 'err'] };
    case 'unfinished': return { text: 'The review did not come to an end, so it says nothing about the work.', more: why ?? '', pill: ['Not finished', 'warn'] };
    default: return null;
  }
});

const END: Record<string, string> = {
  'steady-state': 'The critics had nothing to add.', 'max-turn': 'All rounds were used.', 'cost-cap': 'It reached its limit of tokens.',
  'malformed-output': 'An answer could not be read.', interrupted: 'It was interrupted.',
};
const facts = computed(() => {
  const { config, outcome } = debate.data.value ?? {};
  const all: string[] = [];
  if (config) {
    const critics = [...new Set(config.critic_models)].map((m) => labelOf(HARNESS, m, m)).join(', ');
    all.push(`${plural(config.forks, 'critic')}${critics ? ` (${critics})` : ''} and a proposer${config.proposer_model ? ` (${labelOf(HARNESS, config.proposer_model, config.proposer_model)})` : ''}, up to ${plural(config.max_rounds, 'round')}.`);
  }
  if (outcome && !running.value) {
    const spent = props.task.usage_breakdown?.review?.cost_usd ?? 0;
    all.push([END[outcome.termination], `${plural(outcome.total_attacks, 'problem')} raised`, outcome.wall_seconds && duration(outcome.wall_seconds * 1000), outcome.tokens && `${count(outcome.tokens)} tokens`, spent && cost(spent)]
      .filter(Boolean).join(' · '));
  }
  return all;
});
</script>

<template>
  <OpenSection title="Review" note="Agents argue about the result">
    <template #tools>
      <span v-if="verdict" class="pill" :class="`pill-${verdict.pill[1]}`">{{ verdict.pill[0] }}</span>
      <button v-if="actionsFor(task).includes('review')" type="button" class="btn sm ghost" :title="TASK_ACTIONS.review.title" :disabled="actions.busy(task) || running" @click="actions.run(task, 'review')">
        <AppIcon name="review" :size="12" /> {{ verdict ? 'Review again' : 'Review' }}
      </button>
    </template>
    <LoadState :of="debate" failed="The review could not be loaded.">
      <template #default="{ value }">
        <p v-if="!verdict && !value?.forks?.length" class="debate__quiet">The result has not been reviewed.</p>
        <template v-else>
          <p v-if="verdict" class="debate__verdict">{{ verdict.text }}</p>
          <div v-if="verdict?.more" class="card debate__text"><MarkdownText :text="verdict.more" /></div>
          <p v-for="f in facts" :key="f" class="debate__quiet">{{ f }}</p>
          <p v-if="value?.truncated" class="debate__quiet">A part of the record could not be read, so later rounds are missing.</p>
          <details v-for="fork in value?.forks ?? []" :key="fork.index" class="card debate" :open="running || value!.forks.length === 1 ? true : undefined">
            <summary>
              <AppIcon name="chevron-right" :size="12" />
              <span>Critic {{ fork.index + (value!.forks.some((f) => f.index === 0) ? 1 : 0) }}</span>
              <span class="debate__quiet">{{ plural(new Set(fork.rounds.map((r) => r.round)).size, 'round') }}</span>
            </summary>
            <ol>
              <li v-for="(r, i) in fork.rounds" :key="i">
                <div class="debate__who"><strong>{{ r.role === 'critic' ? 'Critic' : 'Proposer' }}</strong> <span>Round {{ r.round }}, {{ time(r.ts) }}</span></div>
                <MarkdownText :text="r.body" />
              </li>
            </ol>
          </details>
        </template>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.debate__quiet,
.debate__verdict {
  margin: 0;
}
.debate__quiet,
.debate__who > span {
  font-size: 12px;
  font-weight: 400;
  color: var(--ink-3);
}
.debate__text {
  padding: 12px 16px;
}
.debate > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 14px;
  font-weight: 600;
  list-style: none;
  cursor: pointer;
}
.debate > summary::-webkit-details-marker {
  display: none;
}
.debate > summary > svg {
  color: var(--ink-4);
}
.debate[open] > summary > svg {
  rotate: 90deg;
}
.debate > ol {
  margin: 0;
  padding: 0;
  list-style: none;
}
.debate > ol > li {
  padding: 10px 16px 14px;
  border-top: 1px solid var(--rule);
}
.debate__who {
  margin-bottom: 4px;
}
</style>
