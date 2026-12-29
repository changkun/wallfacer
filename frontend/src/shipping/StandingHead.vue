<script setup lang="ts">
// How a repository that makes releases stands: how much is ready to go out, and below it when
// the last release was, or why nothing can be released.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import { answerOf, whyNot } from './answer';
import type { Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
const now = useNow();
const answer = computed(() => answerOf(props.repository));
const newest = computed(() => props.repository.releases[0]);
const why = computed(() => whyNot(props.repository));
</script>

<template>
  <h1 class="standing" :title="answer.hint"><StateGlyph v-if="answer.done" glyph="done" label="" :size="20" />{{ answer.text }}</h1>
  <p v-if="why" class="standing__about">{{ why }}</p>
  <p v-else class="standing__about"><span v-if="newest" :title="dateTime(newest.at, now)">Last release {{ newest.tag }}, {{ ago(newest.at, now) }}</span><template v-else>No release yet</template></p>
</template>

<style scoped>
.standing {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 1.25;
}
.standing__about {
  margin: 2px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
  line-height: 20px;
}
</style>
