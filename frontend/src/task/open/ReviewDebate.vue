<script setup lang="ts">
// The review of the task's work: critics look for problems, its author defends
// it, and what still stands at the end is the outcome.
import { computed } from 'vue';
import { api } from '../../api/client';
import type { ReviewTranscript, Task } from '../../api/types';
import { cost, duration, plural, time } from '../../lib/format';
import { modelName } from '../../models/models';
import { useConfigStore } from '../../stores/config';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task }>();
const settings = useConfigStore();

const debate = keepFresh(useResource(
  (signal) => api<ReviewTranscript>('GET', inWorkspace(`/tasks/${props.task.id}/review/transcript`), undefined, signal),
  { reloadOn: [() => props.task.updated_at] },
), () => !isWorking(props.task) && props.task.status === 'waiting');

const running = computed(() => !!debate.data.value?.running);
const verdict = computed(() => {
  const { review_outcome: outcome, review_unresolved: open, review_reason: why, review_headline: headline } = props.task;
  if (running.value) return { state: 'Running', tone: 'run', more: '' };
  switch (outcome) {
    case 'clean': return { state: 'Nothing found', tone: 'ok', more: '' };
    case 'attacks': return { state: plural(open ?? 0, 'problem'), tone: 'err', more: headline ?? '' };
    case 'unfinished': return { state: 'Not finished', tone: 'warn', more: why ?? '' };
    default: return debate.data.value?.forks?.length ? null : { state: 'Not reviewed', tone: 'neutral', more: '' };
  }
});

const END: Record<string, string> = {
  'steady-state': 'The critics had nothing to add.', 'max-turn': 'All rounds were used.', 'cost-cap': 'It reached its limit of tokens.',
  'malformed-output': 'An answer could not be read.', interrupted: 'It was interrupted.',
};
const facts = computed(() => {
  const { outcome } = debate.data.value ?? {};
  if (!outcome || running.value) return '';
  const spent = props.task.usage_breakdown?.review?.cost_usd ?? 0;
  return [!verdict.value?.more && END[outcome.termination], `${plural(outcome.total_attacks, 'problem')} raised`, outcome.wall_seconds && duration(outcome.wall_seconds * 1000), spent && cost(spent)]
    .filter(Boolean).join(' · ');
});
/** Which models took part, for a tooltip. */
const who = computed(() => {
  const { config } = debate.data.value ?? {};
  const names = (accounts: string[] | null) => accounts?.map((a) => modelName(settings.server, a)).join(', ');
  return config ? `Critics: ${names(config.critics)}. Author: ${names([config.author])}.` : undefined;
});
</script>

<template>
  <OpenSection title="Review">
    <template v-if="verdict" #tools><span class="state" :class="`state-${verdict.tone}`">{{ verdict.state }}</span></template>
    <LoadState :of="debate" failed="The review could not be loaded.">
      <template #default="{ value }">
        <div v-if="verdict?.more" class="card debate__text"><MarkdownText :text="verdict.more" /></div>
        <p v-if="facts" class="debate__quiet" :title="who">{{ facts }}</p>
        <p v-if="value?.truncated" class="debate__quiet">A part of the record could not be read, so later rounds are missing.</p>
        <details v-for="fork in value?.forks ?? []" :key="fork.index" class="card debate" :open="running || value!.forks.length === 1 ? true : undefined">
          <summary>
            <AppIcon name="chevron-right" :size="12" />
            <span>Critic {{ fork.index + (value!.forks.some((f) => f.index === 0) ? 1 : 0) }}</span>
            <span class="debate__quiet">{{ plural(new Set(fork.rounds.map((r) => r.round)).size, 'round') }}</span>
          </summary>
          <ol>
            <li v-for="(r, i) in fork.rounds" :key="i">
              <div class="debate__who"><strong>{{ r.role === 'critic' ? 'Critic' : 'Author of the work' }}</strong> <span>Round {{ r.round }}, {{ time(r.ts) }}</span></div>
              <MarkdownText :text="r.body" />
            </li>
          </ol>
        </details>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.debate__quiet {
  margin: 0;
}
.debate__quiet,
.debate__who > span {
  font-size: var(--fs-sm);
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
  font-weight: var(--fw-medium);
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
