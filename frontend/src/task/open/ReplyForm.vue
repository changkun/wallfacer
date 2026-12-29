<script setup lang="ts">
// The next message to the agent, with the files and all comments on lines that it does not
// have yet, and above it the messages that it has not read. It is one line until somebody
// writes in it.
import { computed, ref } from 'vue';
import type { Task } from '../../api/types';
import FilesField from '../../attachments/FilesField.vue';
import { unsent, useThreadStore } from '../../comments/threads';
import { plural } from '../../lib/format';
import { basename } from '../../lib/paths';
import { firstLine } from '../../lib/plainText';
import { fileSource } from '../../chat/mentions';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import SendButton from '../../ui/SendButton.vue';
import { hint, matches } from '../../ui/shortcuts';
import { takesMessages } from '../messages';
import { answerTexts } from '../readyTexts';
import { aboutTask, useReplyStore } from './reply';
import UnreadMessages from './UnreadMessages.vue';

const props = defineProps<{ task: Task; /** The comments are read beside it. */ besideComments?: boolean }>();
/** Whether somebody uses it. Whoever shows it says when they have gone on to something else. */
const used = defineModel<boolean>('used', { required: true });
const emit = defineEmits<{ goto: [comment: string] }>();

const replies = useReplyStore();
const reply = computed(() => replies.of(props.task.id));
const threads = useThreadStore();
const about = computed(() => aboutTask(props.task.id));
const given = computed(() => unsent(threads.of(about.value)));
const comments = computed(() => [
  ...given.value.map((t) => ({ id: t.id, path: t.path, line: t.to, text: t.said.at(-1)?.text ?? '' })),
  ...replies.written(props.task.id).map((c) => ({ id: c.at, path: c.path, line: c.line, text: c.text })),
]);
const text = computed({ get: () => reply.value.text, set: (v) => replies.write(props.task.id, v) });
const files = computed({ get: () => reply.value.files, set: (v) => replies.attach(props.task.id, v) });

const field = ref<InstanceType<typeof FilesField> | null>(null);
const isRead = computed(() => takesMessages(props.task));
// A comment does not open it: it would grow over the words that are read.
const open = computed(() => used.value || !!text.value || files.value.length > 0 || !!field.value?.problem);
const problem = computed(() => {
  if (!isRead.value) return 'This task was cancelled. Retry it to send messages.';
  if (field.value?.problem) return field.value.problem;
  return text.value.trim() || files.value.length || comments.value.length ? '' : 'Enter a message.';
});
// Work that has landed is not changed by a message; what the agent does next lands after it.
const placeholder = computed(() => (props.task.status === 'done' ? 'Ask for more changes' : 'Reply to the agent'));
const verb = computed(() => (comments.value.length ? `Send with ${plural(comments.value.length, 'comment')}` : 'Send'));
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
  <div class="reply" @focusin="used = true" @keydown="onKeydown">
    <UnreadMessages :task="task" @edit="field?.focus()" />
    <FilesField ref="field" v-model="text" v-model:files="files" :of="task.id" :rows="2" :line="!open" :sources="[fileSource, answerTexts]" label="Message to the agent" :placeholder="placeholder">
      <SendButton v-if="open || comments.length" class="reply__send" :label="verb" :disabled="!!problem" :busy="sending.busy()" :title="problem || hint('submit')" @click="send">
        <AppIcon name="send" :size="12" /> {{ sending.busy() ? 'Sending…' : verb }}
      </SendButton>
    </FilesField>
    <p v-if="sending.error.value" class="reply__error" role="alert">{{ sending.error.value }}</p>
    <p v-else-if="!isRead" class="reply__quiet">{{ problem }}</p>
    <p v-if="threads.failed(about)" class="reply__error" role="alert">
      The comments could not be loaded. {{ threads.failed(about) }} <button type="button" class="btn quiet" @click="threads.load(about)">Retry</button>
    </p>
    <ul v-if="open && !besideComments && comments.length" class="reply__comments" aria-label="Attached comments">
      <li v-for="c in comments" :key="c.id">
        <button type="button" class="reply__comment" @click="emit('goto', c.id)">
          <span class="reply__place" :title="c.path">{{ basename(c.path) }}{{ c.line ? `:${c.line}` : '' }}</span>
          <span class="reply__says">{{ firstLine(c.text) }}</span>
        </button>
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
  max-height: 108px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.reply__comments > li + li {
  border-top: 1px solid var(--rule);
}
.reply__comment {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 30px;
  padding: 0 12px;
  border: none;
  background: none;
  font: var(--fs-sm) / 1.5 var(--font-sans);
  text-align: left;
  cursor: pointer;
}
.reply__comment:hover {
  background: var(--bg-hover);
}
.reply__place {
  flex: none;
  max-width: 40%;
  color: var(--ink-3);
}
.reply__says {
  flex: 1;
  min-width: 0;
  color: var(--ink);
}
.reply__place,
.reply__says {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
