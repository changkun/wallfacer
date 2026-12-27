<script setup lang="ts">
// The next message to the agent, with the files and the comments on lines that go with it, and
// above it those that it has not read. It is the same on the overview and beside
// the changes.
import { computed, ref } from 'vue';
import type { Task } from '../../api/types';
import FilesField from '../../attachments/FilesField.vue';
import { plural } from '../../lib/format';
import { fileSource } from '../../chat/mentions';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import { hint, matches } from '../../ui/shortcuts';
import { takesMessages } from '../messages';
import { answerTexts } from '../readyTexts';
import type { LineComment } from './diff';
import { useReplyStore } from './reply';
import UnreadMessages from './UnreadMessages.vue';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ goto: [comment: LineComment] }>();

const replies = useReplyStore();
const reply = computed(() => replies.of(props.task.id));
const written = computed(() => reply.value.comments.filter((c) => c.text.trim()));
const text = computed({ get: () => reply.value.text, set: (v) => replies.write(props.task.id, v) });
const files = computed({ get: () => reply.value.files, set: (v) => replies.attach(props.task.id, v) });

const field = ref<InstanceType<typeof FilesField> | null>(null);
const open = computed(() => takesMessages(props.task));
const problem = computed(() => {
  if (!open.value) return 'The task was cancelled, so no agent reads this. What you wrote is kept.';
  if (field.value?.problem) return field.value.problem;
  return text.value.trim() || files.value.length || written.value.length ? '' : 'Write something first.';
});
// Work that has landed is not changed by a message; what the agent does next lands after it.
const placeholder = computed(() => (props.task.status === 'done'
  ? 'Tell the agent what else to do. It goes on in the same conversation.'
  : 'Tell the agent what to change, or answer its question.'));
defineExpose({ focus: () => field.value?.focus() });
const sending = useAction(() => replies.send(props.task.id), { failed: 'The message was not sent.', inline: true });
async function send() {
  if (!problem.value) await sending.run();
}
function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e) || e.defaultPrevented) return;
  e.preventDefault();
  void send();
}
</script>

<template>
  <div class="reply" @keydown="onKeydown">
    <UnreadMessages :task="task" @edit="field?.focus()" />
    <FilesField ref="field" v-model="text" v-model:files="files" :of="task.id" :rows="2" :sources="[fileSource, answerTexts]" label="Message to the agent" :placeholder="placeholder">
      <button type="button" class="btn sm reply__send" :disabled="!!problem || sending.busy()" :title="problem || hint('submit')" @click="send">
        <AppIcon name="send" :size="12" /> {{ sending.busy() ? 'Sending…' : written.length ? `Send with ${plural(written.length, 'comment')}` : 'Send' }}
      </button>
    </FilesField>
    <p v-if="sending.error.value" class="reply__error" role="alert">{{ sending.error.value }}</p>
    <p v-else-if="!open" class="reply__quiet">{{ problem }}</p>
    <ul v-if="reply.comments.length" class="reply__comments" aria-label="Comments that go with the message">
      <li v-for="c in reply.comments" :key="c.at">
        <button type="button" class="reply__place" :title="`Show ${c.path}, line ${c.line}`" @click="emit('goto', c)">{{ c.path.split('/').at(-1) }}:{{ c.line }}</button>
        <span class="reply__comment">{{ c.text.trim() || 'Nothing written yet' }}</span>
        <button type="button" class="icon-btn sm" :aria-label="`Remove the comment on ${c.path}, line ${c.line}`" @click="replies.remove(task.id, c.at)"><AppIcon name="close" :size="12" /></button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.reply {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.reply__send {
  margin-left: auto;
}
.reply__error,
.reply__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.reply__error {
  color: var(--err-ink);
}
.reply__comments {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 2px 6px 2px 12px;
  list-style: none;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.reply__comments > li {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 30px;
  font-size: var(--fs-sm);
}
.reply__comments > li + li {
  border-top: 1px solid var(--rule);
}
.reply__place {
  flex: none;
  max-width: 40%;
  overflow: hidden;
  padding: 0;
  border: none;
  background: none;
  font: var(--fw-medium) var(--fs-10) / 1.5 var(--font-sans);
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}
.reply__place:hover {
  text-decoration: underline;
}
.reply__comment {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
