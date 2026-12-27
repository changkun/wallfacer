<script setup lang="ts">
// What agents say about a pull request: that they can read it, how far they are, and what
// they found.
import { computed } from 'vue';
import { api } from '../../api/client';
import type { Full } from '../../api/types';
import type { PullReadingAnswer } from '../../api/types.gen';
import { duration, instant, plural } from '../../lib/format';
import { ANSWER_PROBLEM } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { inWorkspace } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import type { PullPlace, Reading } from './draft';

const props = defineProps<{ place: PullPlace; reading: Reading | null; /** The last commit of the pull request. */ head: string }>();
const emit = defineEmits<{ begun: [Full<PullReadingAnswer>] }>();

const now = useNow();
const starting = useAction(async () => {
  emit('begun', await api<Full<PullReadingAnswer>>('POST', inWorkspace('/shipping/review/reading'), props.place));
}, { failed: 'No agent reads it.', inline: true });

const found = computed(() => {
  const { findings, refuted } = props.reading!;
  if (findings.length) return `${plural(findings.length, 'fault')} found, now in your review.${refuted ? ` ${refuted} more did not hold up when another agent checked.` : ''}`;
  return refuted ? `No faults found. ${refuted} did not hold up when another agent checked.` : 'No faults found.';
});
const outdated = computed(() => props.reading?.state === 'done' && props.reading.head !== props.head);
</script>

<template>
  <section class="reading" aria-label="What agents say">
    <template v-if="!reading">
      <button type="button" class="btn sm" :disabled="starting.busy()" @click="starting.run()">Have agents read it</button>
      <p class="reading__quiet">Only you see what they find.</p>
    </template>
    <p v-else-if="reading.state === 'looking' || reading.state === 'checking'" class="reading__quiet" role="status">
      <AppIcon name="spinner" :size="13" />
      {{ reading.state === 'looking' ? 'An agent looks for faults' : 'Another agent checks what was found' }} · {{ duration(Math.max(0, now - instant(reading.since))) }}
    </p>
    <template v-else>
      <p v-if="reading.state === 'failed'" role="alert">It was not read. {{ reading.problem ? ANSWER_PROBLEM[reading.problem] : '' }}</p>
      <template v-else>
        <MarkdownText :text="reading.summary" />
        <p class="reading__quiet">{{ found }}</p>
        <p v-if="reading.problem">Nobody checked this a second time. {{ ANSWER_PROBLEM[reading.problem] }}</p>
        <p v-if="outdated">There are new commits since.</p>
      </template>
      <button v-if="reading.state === 'failed' || reading.problem || outdated" type="button" class="btn quiet" :disabled="starting.busy()" @click="starting.run()">Read it again</button>
    </template>
    <p v-if="starting.error.value" class="reading__error" role="alert">{{ starting.error.value }}</p>
  </section>
</template>

<style scoped>
.reading {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  font-size: var(--fs-base);
  line-height: 1.5;
}
.reading > p {
  margin: 0;
}
.reading > .btn.quiet {
  margin-left: -8px;
}
.reading .reading__quiet {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
}
.reading .reading__error {
  color: var(--err-ink);
}
</style>
