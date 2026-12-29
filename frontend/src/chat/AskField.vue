<script setup lang="ts">
// At the foot of a phone, a line to an agent about what the page shows. It goes to a chat of
// its own, which opens over the page. A wider window has the chat beside the page for this.
import { ref } from 'vue';
import { PHONE, useMedia } from '../lib/useSize';
import { useAction } from '../ui/action';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import SendButton from '../ui/SendButton.vue';
import { useChatWindowStore } from './chatWindow';
import { useSubjectStore, withSubject, type Subject } from './subject';

defineSlots<{ /** Beside the line while nobody writes. */ rest?: () => unknown }>();
const props = defineProps<{ label: string; /** What the message says besides the words of the person. */ also?: (words: string) => string }>();
const phone = useMedia(PHONE);
const chat = useChatWindowStore();
const subject = useSubjectStore();

const text = ref('');
const asking = useAction(async (words: string, about: Subject | null) => {
  const message = { text: props.also?.(words) ?? words };
  chat.ask(about ? await withSubject(message, about) : message);
  text.value = '';
}, { failed: 'The message was not sent.', inline: true });
</script>

<template>
  <AtFoot v-if="phone">
    <p v-if="asking.error.value" class="ask-field__error" role="alert">{{ asking.error.value }}</p>
    <MarkdownField v-model="text" small :rows="1" :label="label" :placeholder="label">
      <template v-if="$slots.rest" #rest><slot name="rest" /></template>
      <SendButton icon label="Send" :disabled="!text.trim()" :busy="asking.busy()" @click="asking.run(text.trim(), subject.here)" />
    </MarkdownField>
  </AtFoot>
</template>

<style scoped>
.ask-field__error {
  margin: 0 0 6px 6px;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
</style>
