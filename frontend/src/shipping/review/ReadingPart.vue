<script setup lang="ts">
// What agents say about a pull request: that they can read it, how far they are, and how
// many problems they found.
import { computed } from 'vue';
import type { PullReadingAnswer } from '../../api/types.gen';
import { t, tn } from '../../i18n';
import { duration, instant } from '../../lib/format';
import { ANSWER_PROBLEM } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { call } from '../../stores/call';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import type { PullPlace, Reading } from './draft';

const props = defineProps<{ place: PullPlace; reading: Reading | null; /** The last commit of the pull request. */ head: string }>();
const emit = defineEmits<{ begun: [PullReadingAnswer] }>();

const now = useNow();
const starting = useAction(async () => {
  emit('begun', await call('POST /shipping/review/reading', { body: props.place }));
}, { failed: t('The agent review was not started.'), inline: true });

const verdict = computed(() => {
  const { findings, refuted } = props.reading!;
  if (!findings.length) return { text: t('No problems found'), hint: refuted ? t('A second check ruled out {0}.', refuted) : undefined };
  return { text: tn(findings.length, '{0} problem', '{0} problems'), hint: refuted ? t('A second check ruled out {0} more.', refuted) : undefined };
});
const outdated = computed(() => props.reading?.state === 'done' && props.reading.head !== props.head);
</script>

<template>
  <section class="reading" aria-label="Agent review">
    <template v-if="!reading">
      <button type="button" class="btn sm" :disabled="starting.busy()" @click="starting.run()">Agent review</button>
      <p class="reading__quiet">Only you see the result.</p>
    </template>
    <p v-else-if="reading.state === 'looking' || reading.state === 'checking'" class="reading__quiet" role="status">
      <AppIcon name="spinner" :size="13" />
      {{ reading.state === 'looking' ? t('An agent is reviewing the changes') : t('Another agent is checking the findings') }} · {{ duration(Math.max(0, now - instant(reading.since))) }}
    </p>
    <template v-else>
      <p v-if="reading.state === 'failed'" role="alert">The agent review failed. {{ reading.problem ? ANSWER_PROBLEM[reading.problem] : '' }}</p>
      <template v-else>
        <h2 class="reading__verdict" :title="verdict.hint">{{ verdict.text }}</h2>
        <MarkdownText :text="reading.summary" />
        <p v-if="reading.problem">Not checked a second time. {{ ANSWER_PROBLEM[reading.problem] }}</p>
        <p v-if="outdated">New commits since this review.</p>
      </template>
      <button v-if="reading.state === 'failed' || reading.problem || outdated" type="button" class="btn quiet at-edge" :disabled="starting.busy()" aria-label="Rerun agent review" @click="starting.run()">Rerun</button>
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
.reading .reading__verdict {
  margin: 0;
  font-size: var(--fs-lg);
  font-weight: var(--fw-medium);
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
