<script setup lang="ts">
// Writes a comment or an answer. What was typed stays when it was not saved. Whoever wants to
// keep it for longer than the field is there binds the text, and empties it when it was sent.
import { nextTick, onMounted, ref } from 'vue';
import { fileSource } from '../chat/mentions';
import { useAction } from '../ui/action';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import SendButton from '../ui/SendButton.vue';

const props = withDefaults(defineProps<{
  label: string;
  placeholder?: string;
  /** What the button says. */
  verb?: string;
  /** The button to leave without sending, if there is one. */
  undo?: string;
  /** Whether the person has just asked for the field. */
  focus?: boolean;
  send: (text: string) => unknown;
}>(), { placeholder: undefined, verb: 'Send', undo: '', focus: true });
const emit = defineEmits<{ sent: []; undo: [] }>();

const text = defineModel<string>({ default: '' });
const field = ref<InstanceType<typeof MarkdownField> | null>(null);
onMounted(async () => {
  await nextTick();
  if (props.focus) field.value?.focus();
});

const action = useAction(async () => props.send(text.value.trim()), { failed: 'The comment was not saved.', inline: true });
async function submit() {
  if (text.value.trim() && await action.run()) emit('sent');
}
function onKeydown(e: KeyboardEvent) {
  const enter = e.key === 'Enter' && (e.metaKey || e.ctrlKey);
  if (!enter && e.key !== 'Escape') return;
  // It is for this field. What is around it stays open and is not sent.
  e.preventDefault();
  e.stopPropagation();
  if (enter) void submit();
  else if (props.undo && !text.value.trim()) emit('undo');
  else (document.activeElement as HTMLElement | null)?.blur();
}
</script>

<template>
  <AtFoot v-slot="{ there }" :about="label" :leave="undo" @leave="emit('undo')">
    <form class="comment-form" @submit.prevent="submit" @keydown="onKeydown">
      <MarkdownField ref="field" v-model="text" :rows="2" small :sources="[fileSource]" :label="label" :placeholder="placeholder ?? label">
        <span class="comment-form__gap" />
        <slot />
        <button v-if="undo && !there" type="button" class="btn quiet" @click="emit('undo')">{{ undo }}</button>
        <SendButton type="submit" :label="verb" :disabled="!text.trim()" :busy="action.busy()" />
      </MarkdownField>
      <p v-if="action.error.value" role="alert">{{ action.error.value }}</p>
    </form>
  </AtFoot>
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
