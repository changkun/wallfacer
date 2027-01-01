<script setup lang="ts">
// The question at the end of the last answer of the agent. The work waits for it, so it stands
// before everything else. On a phone the field for the reply is under the thumb already.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import { PHONE, useMedia } from '../../lib/useSize';
import MarkdownText from '../../ui/MarkdownText.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import { questionOf } from '../notes';
import { askedIn } from './question';

const props = defineProps<{ task: TaskRecord }>();
const emit = defineEmits<{ reply: [] }>();
const phone = useMedia(PHONE);

/** The first line of it, where the answer has nothing that is marked as the question. */
const text = computed(() => askedIn(props.task.result, props.task.question)?.question ?? questionOf(props.task));
</script>

<template>
  <section class="question" aria-label="Question">
    <span class="question__mark"><StateGlyph glyph="wait" label="" :size="14" /></span>
    <MarkdownText class="question__text" :text="text" />
    <button v-if="!phone" type="button" class="btn quiet" @click="emit('reply')">Reply</button>
  </section>
</template>

<style scoped>
.question {
  --line: 20px;
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 8px 10px 12px;
  border-radius: var(--r-lg);
  background: var(--tint-amber);
}
.question__mark {
  display: flex;
  flex: none;
  align-items: center;
  height: var(--line);
}
.question__text {
  flex: 1;
  min-width: 0;
  line-height: var(--line);
}
/* It stands beside the first line. */
.question > .btn {
  margin-block: calc((var(--line) - var(--h-control-sm)) / 2);
  color: var(--ink);
}
@media (max-width: 860px) {
  .question {
    --line: 24px;
  }
}
</style>
