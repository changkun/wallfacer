<script setup lang="ts">
// The next message to the agent, with the files and all comments on lines that it does not
// have yet, and above it the messages that it has not read. It is the same on the overview and
// beside the changes.
import { computed, ref } from 'vue';
import type { Task } from '../../api/types';
import FilesField from '../../attachments/FilesField.vue';
import { unsent, useThreadStore } from '../../comments/threads';
import { plural } from '../../lib/format';
import { basename } from '../../lib/paths';
import { fileSource } from '../../chat/mentions';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import { hint, matches } from '../../ui/shortcuts';
import { takesMessages } from '../messages';
import { answerTexts } from '../readyTexts';
import { aboutTask, useReplyStore } from './reply';
import UnreadMessages from './UnreadMessages.vue';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ goto: [comment: string] }>();

const replies = useReplyStore();
const reply = computed(() => replies.of(props.task.id));
const threads = useThreadStore();
const about = computed(() => aboutTask(props.task.id));
const comments = computed(() => [
  ...unsent(threads.of(about.value)).map((t) => ({ id: t.id, path: t.path, line: t.to, text: t.said.at(-1)?.text ?? '' })),
  ...replies.written(props.task.id).map((c) => ({ id: c.at, path: c.path, line: c.line, text: c.text })),
]);
const text = computed({ get: () => reply.value.text, set: (v) => replies.write(props.task.id, v) });
const files = computed({ get: () => reply.value.files, set: (v) => replies.attach(props.task.id, v) });

const field = ref<InstanceType<typeof FilesField> | null>(null);
const open = computed(() => takesMessages(props.task));
const problem = computed(() => {
  if (!open.value) return 'The task was cancelled, so no agent reads this. What you wrote is kept.';
  if (field.value?.problem) return field.value.problem;
  return text.value.trim() || files.value.length || comments.value.length ? '' : 'Write something first.';
});
// Work that has landed is not changed by a message; what the agent does next lands after it.
const placeholder = computed(() => (props.task.status === 'done' ? 'Tell the agent what else to do' : 'Tell the agent what to change'));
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
        <AppIcon name="send" :size="12" /> {{ sending.busy() ? 'Sending…' : comments.length ? `Send with ${plural(comments.length, 'comment')}` : 'Send' }}
      </button>
    </FilesField>
    <p v-if="sending.error.value" class="reply__error" role="alert">{{ sending.error.value }}</p>
    <p v-else-if="!open" class="reply__quiet">{{ problem }}</p>
    <p v-if="threads.failed(about)" class="reply__error" role="alert">
      The comments could not be loaded. {{ threads.failed(about) }} <button type="button" class="btn quiet" @click="threads.load(about)">Try again</button>
    </p>
    <ul v-if="comments.length" class="reply__comments" aria-label="Comments that go with the message">
      <li v-for="c in comments" :key="c.id">
        <button type="button" class="reply__comment" @click="emit('goto', c.id)">
          <span class="reply__place" :title="c.path">{{ basename(c.path) }}{{ c.line ? `:${c.line}` : '' }}</span>
          <span class="reply__says">{{ c.text.trim().split('\n')[0] }}</span>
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
  margin: 0;
  padding: 0;
  overflow: clip;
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
