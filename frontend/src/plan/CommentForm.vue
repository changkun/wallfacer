<script setup lang="ts">
// Writes a comment or an answer. What was typed stays when it was not sent.
import { onMounted, ref } from 'vue';
import { useAction } from '../ui/action';
import MarkdownField from '../ui/markdown/MarkdownField.vue';

const props = defineProps<{
  label: string;
  send: (text: string) => Promise<unknown>;
  /** Shows a button to leave without sending. */
  cancellable?: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

const text = ref('');
const field = ref<InstanceType<typeof MarkdownField> | null>(null);
onMounted(() => field.value?.focus());

const action = useAction(() => props.send(text.value.trim()), { failed: 'This was not sent.', inline: true });
async function submit() {
  if (!text.value.trim() || !(await action.run())) return;
  text.value = '';
  emit('close');
}
</script>

<template>
  <form class="comment-form" @submit.prevent="submit" @keydown.meta.enter.prevent="submit" @keydown.ctrl.enter.prevent="submit">
    <MarkdownField ref="field" v-model="text" :rows="2" small :label="label" :placeholder="label">
      <span class="comment-form__gap" />
      <slot />
      <button v-if="cancellable" type="button" class="btn quiet" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn sm" :disabled="!text.trim() || action.busy()">{{ action.busy() ? 'Sending…' : 'Send' }}</button>
    </MarkdownField>
    <p v-if="action.error.value" role="alert">{{ action.error.value }}</p>
  </form>
</template>

<style scoped>
.comment-form {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.comment-form p {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
.comment-form__gap {
  flex: 1;
}
</style>
