<script setup lang="ts">
// The field for a comment on a line of the changes. What is in it stays in the browser until
// it is saved, or sent with the message. A phone has its fields at the foot, one at a time, so a
// comment that was begun earlier is only its words there until somebody goes on with it.
import { ref, watch } from 'vue';
import CommentForm from '../../comments/CommentForm.vue';
import { useGiving } from '../../comments/giving';
import { PHONE, useMedia } from '../../lib/useSize';
import type { LineComment } from './diff';
import { aboutTask, useReplyStore } from './reply';

const props = defineProps<{ task: string; draft: LineComment; focus?: boolean }>();
const replies = useReplyStore();
const phone = useMedia(PHONE);
const goesOn = ref(false);
watch(() => props.focus, (now) => { goesOn.value = !!now; }, { immediate: true });

const give = useGiving();
async function save(text: string, atOnce: boolean) {
  const { task, draft } = props;
  const thread = await replies.post(task, { ...draft, text });
  if (atOnce) give(aboutTask(task), thread);
}
</script>

<template>
  <button v-if="phone && !goesOn" type="button" class="line-draft" title="Continue writing" @click="goesOn = true">
    <span>{{ draft.text.trim() || t('Empty comment') }}</span> Not sent
  </button>
  <CommentForm
    v-else :model-value="draft.text" :label="t('Comment on line {0}', draft.line)" placeholder="What should be different here?" verb="Comment" undo="Cancel" :focus="focus || phone"
    agent :send="save" @update:model-value="replies.comment(task, { ...draft, text: $event })" @undo="replies.remove(task, draft.at)"
  />
</template>

<style scoped>
.line-draft {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 40px;
  padding: 0 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  color: var(--ink-3);
  font: var(--fs-sm) / 1.5 var(--font-sans);
  text-align: left;
  white-space: nowrap;
}
.line-draft > span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--ink);
}
</style>
