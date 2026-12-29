<script setup lang="ts">
// The problems that a review has found, a line for each, and what the review was.
import { computed, markRaw } from 'vue';
import type { ReviewTranscript } from '../../api/types.gen';
import { cost as money, duration, plural } from '../../lib/format';
import { basename } from '../../lib/paths';
import { plainText } from '../../lib/plainText';
import { modelName } from '../../models/models';
import { useConfigStore } from '../../stores/config';
import CheckList from './CheckList.vue';
import type { Check } from './checks';
import FaultShown from './FaultShown.vue';
import { faultsOf, type Fault } from './faults';
import ReviewTalk from './ReviewTalk.vue';

const props = defineProps<{ review: ReviewTranscript; cost?: number }>();
const settings = useConfigStore();

const shown = markRaw(FaultShown);
const STANDING: Record<Fault['standing'], Pick<Check, 'word' | 'standing'>> = {
  open: { word: 'Open', standing: 'failed' }, confirmed: { word: 'Confirmed', standing: 'failed' }, disputed: { word: 'Disputed', standing: 'failed' },
  dismissed: { word: 'Dismissed', standing: 'dismissed' },
};
const found = computed(() => faultsOf(props.review.forks));
const faults = computed((): Check[] => found.value.faults.map((fault, i) => ({
  key: `${i}:${fault.id}`, where: { text: basename(fault.place), title: fault.place }, name: plainText(fault.says), ...STANDING[fault.standing],
  opens: { is: shown, props: { fault } },
})));

const END: Record<string, string> = { 'cost-cap': 'Token limit reached', 'malformed-output': 'A reply could not be read', interrupted: 'Interrupted' };
const facts = computed(() => {
  const { outcome, forks, running } = props.review;
  if (!outcome || running) return '';
  const rounds = Math.max(0, ...forks.flatMap((f) => f.rounds.map((r) => r.round)));
  return [plural(forks.length, 'reviewer'), plural(rounds, 'round'), outcome.wall_seconds && duration(outcome.wall_seconds * 1000), props.cost && money(props.cost), END[outcome.termination]]
    .filter(Boolean).join(' · ');
});
/** Which models took part, for a tooltip. */
const who = computed(() => {
  const { config } = props.review;
  const names = (accounts: string[]) => accounts.map((a) => modelName(settings.server, a)).join(', ');
  return config ? `Reviewers: ${names(config.critics)}. Agent: ${names([config.author])}.` : undefined;
});
</script>

<template>
  <CheckList v-if="faults.length" :checks="faults" label="Problems" />
  <ReviewTalk v-if="found.rest.length" :said="found.rest" />
  <p v-if="review.truncated" class="review__facts">Later rounds could not be loaded.</p>
  <p v-if="facts" class="review__facts" :title="who">{{ facts }}</p>
</template>

<style scoped>
.review__facts {
  margin: 8px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
