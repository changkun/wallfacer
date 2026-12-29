<script setup lang="ts">
// How a repository stands: how much is ready to go out, and below it when the last release was,
// or why nothing can be released. With nothing to release it is one quiet line.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { amountOf, answerOf, releases, whyNot } from './answer';
import type { Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
const now = useNow();
const answer = computed(() => answerOf(props.repository));
const newest = computed(() => props.repository.releases[0]);
const why = computed(() => whyNot(props.repository));
const last = computed(() => newest.value && `Last release ${newest.value.tag}, ${ago(newest.value.at, now.value)}`);
</script>

<template>
  <h1 v-if="answer.done" class="standing__about" :title="newest && dateTime(newest.at, now)">{{ [answer.text, last].filter(Boolean).join(' · ') }}</h1>
  <template v-else>
    <h1 class="standing" :title="answer.hint">{{ answer.text }}</h1>
    <p v-if="why" class="standing__about">{{ why }}</p>
    <p v-else-if="last" class="standing__about"><span :title="dateTime(newest!.at, now)">{{ last }}</span></p>
    <p v-else class="standing__about">{{ releases(repository) ? 'No release yet' : `${amountOf(repository.waiting)} on ${repository.branch}` }}</p>
  </template>
</template>

<style scoped>
/* One line beside its button, on a phone too. */
.standing {
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.standing__about {
  margin: 2px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
  font-weight: 400;
  line-height: 20px;
}
</style>
