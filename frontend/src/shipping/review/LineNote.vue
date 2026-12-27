<script setup lang="ts">
// What the person says about a line of a pull request: the words, or the field while they
// are being written.
import CommentForm from '../../comments/CommentForm.vue';
import type { LineComment } from '../../task/open/diff';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';

defineProps<{ comment: LineComment; writing: boolean }>();
const emit = defineEmits<{ write: [text: string]; edit: []; done: []; remove: [] }>();
</script>

<template>
  <CommentForm
    v-if="writing" :model-value="comment.text" :label="`Comment on line ${comment.line}`" placeholder="What should be different here?" verb="OK" undo="Remove"
    :send="() => emit('done')" @update:model-value="emit('write', $event)" @undo="emit('remove')"
  />
  <div v-else class="line-note">
    <MarkdownText typed :text="comment.text || 'Nothing written yet'" @click="emit('edit')" />
    <button type="button" class="icon-btn sm" aria-label="Change the comment" title="Change the comment" @click="emit('edit')"><AppIcon name="edit" :size="13" /></button>
  </div>
</template>

<style scoped>
.line-note {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 6px 6px 6px 12px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.line-note > .markdown-text {
  flex: 1;
  font-size: var(--fs-base);
  line-height: 1.5;
  cursor: pointer;
}
</style>
