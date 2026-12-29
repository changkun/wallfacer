<script setup lang="ts">
// Writes on GitHub in the person's name: in the thread of a comment, or below the
// pull request.
import { ref } from 'vue';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import MarkdownField from '../ui/markdown/MarkdownField.vue';

const props = defineProps<{ folder: string; number: number; /** Of the comment that is answered. */ thread?: string; label: string; /** The text to begin with. */ start?: string }>();
const emit = defineEmits<{ close: [] }>();

const text = ref(props.start ?? '');
const posting = useAction((body: BodyOf<'POST /shipping/reviews/answer'>) => call('POST /shipping/reviews/answer', { body }), {
  failed: 'The reply was not posted.', done: 'Reply posted on GitHub', inline: true,
});
async function post() {
  if (await posting.run({ folder: props.folder, number: props.number, thread: props.thread, text: text.value.trim() })) emit('close');
}
</script>

<template>
  <div class="answer">
    <MarkdownField v-model="text" small :rows="2" :label="label" :placeholder="label">
      <div class="answer__actions">
        <button type="button" class="btn quiet" @click="$emit('close')">Cancel</button>
        <button type="button" class="btn sm" :disabled="!text.trim() || posting.busy()" @click="post">{{ posting.busy() ? 'Posting…' : 'Post' }}</button>
      </div>
    </MarkdownField>
    <p v-if="posting.error.value" class="answer__error" role="alert">{{ posting.error.value }}</p>
  </div>
</template>

<style scoped>
.answer {
  min-width: 0;
  margin: 6px 0;
}
.answer__actions {
  display: flex;
  gap: 4px;
  margin-left: auto;
}
.answer__error {
  margin: 6px 0 0;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
</style>
