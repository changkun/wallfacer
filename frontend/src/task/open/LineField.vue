<script setup lang="ts">
// The field for a comment on a line of the changes. What is in it stays in the browser until
// it is saved, or sent with the message.
import CommentForm from '../../comments/CommentForm.vue';
import type { LineComment } from './diff';
import { useReplyStore } from './reply';

defineProps<{ task: string; draft: LineComment; focus?: boolean }>();
const replies = useReplyStore();
</script>

<template>
  <CommentForm
    :model-value="draft.text" :label="`Comment on line ${draft.line}`" placeholder="What should be different here?" verb="Comment" undo="Cancel" :focus="focus"
    :send="(text) => replies.post(task, { ...draft, text })" @update:model-value="replies.comment(task, { ...draft, text: $event })" @undo="replies.remove(task, draft.at)"
  />
</template>
