<script setup lang="ts">
// Writes a comment or an answer. What was typed stays when it was not sent.
import { onMounted, ref } from 'vue';
import { useAction } from '../ui/action';

const props = defineProps<{
  label: string;
  send: (text: string) => Promise<unknown>;
  /** Shows a button to leave without sending. */
  cancellable?: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

const text = ref('');
const field = ref<HTMLTextAreaElement | null>(null);
onMounted(() => field.value?.focus({ preventScroll: true }));

const action = useAction(() => props.send(text.value.trim()), { failed: 'This was not sent.', inline: true });
async function submit() {
  if (!text.value.trim() || !(await action.run())) return;
  text.value = '';
  emit('close');
}
</script>

<template>
  <form class="comment-form" @submit.prevent="submit" @keydown.meta.enter.prevent="submit" @keydown.ctrl.enter.prevent="submit">
    <textarea ref="field" v-model="text" rows="3" :aria-label="label" :placeholder="label" />
    <p v-if="action.error.value" role="alert">{{ action.error.value }}</p>
    <div>
      <button type="submit" class="btn sm" :disabled="!text.trim() || action.busy()">{{ action.busy() ? 'Sending…' : 'Send' }}</button>
      <button v-if="cancellable" type="button" class="btn sm ghost" @click="emit('close')">Cancel</button>
      <slot />
    </div>
  </form>
</template>

<style scoped>
.comment-form {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.comment-form textarea {
  box-sizing: border-box;
  width: 100%;
  padding: 6px 8px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg);
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  line-height: 1.45;
  resize: vertical;
}
.comment-form textarea:focus {
  border-color: var(--ink-4);
  outline: none;
}
.comment-form p {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
.comment-form div {
  display: flex;
  gap: 6px;
}
@media (max-width: 720px) {
  .comment-form textarea {
    font-size: 16px;
  }
}
</style>
