<script setup lang="ts">
// Writes a comment or an answer. What was typed stays when it was not saved. Whoever wants to
// keep it for longer than the field is there binds the text, and empties it when it was sent.
//
// Where an agent works on comments, a tick says that it gets this one at once. Without it the
// comment stays at its line, and goes with those that are sent later.
import { computed, nextTick, onMounted, ref } from 'vue';
import { fileSource } from '../chat/mentions';
import { t } from '../i18n';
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
  /** Whether an agent works on it, */
  agent?: boolean;
  /** and whether the tick is off at first. */
  unticked?: boolean;
  send: (text: string, atOnce: boolean) => unknown;
}>(), { placeholder: undefined, verb: t('Send'), undo: '', focus: true });
const emit = defineEmits<{ sent: []; undo: [] }>();

const text = defineModel<string>({ default: '' });
const atOnce = ref(props.agent && !props.unticked);
const says = computed(() => (atOnce.value ? t('Send') : props.verb));
const field = ref<InstanceType<typeof MarkdownField> | null>(null);
onMounted(async () => {
  await nextTick();
  if (props.focus) field.value?.focus();
});

const action = useAction(async () => props.send(text.value.trim(), atOnce.value), { failed: t('The comment was not saved.'), inline: true });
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
      <MarkdownField ref="field" v-model="text" :sources="[fileSource]" :rows="agent ? 2 : 1" kind="comment" :label="label" :placeholder="placeholder ?? label">
        <label v-if="agent" class="comment-form__agent"><input v-model="atOnce" type="checkbox"> <span>Send to agent</span></label>
        <slot />
        <button v-if="undo && !there" type="button" class="btn quiet" @click="emit('undo')">{{ undo }}</button>
        <SendButton type="submit" :label="says" :disabled="!text.trim()" :busy="action.busy()" />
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
.comment-form__agent {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: var(--in);
  margin-right: 6px;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  white-space: nowrap;
  cursor: pointer;
}
.comment-form__agent > input {
  margin: 0;
}
.comment-form p {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
