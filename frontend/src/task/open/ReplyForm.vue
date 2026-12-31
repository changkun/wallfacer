<script setup lang="ts">
// The next message to the agent, with the files and all comments on lines that it does not
// have yet, and above it the messages that it has not read.
import { computed, ref } from 'vue';
import type { Task } from '../../api/types';
import FilesField from '../../attachments/FilesField.vue';
import { unsent, useThreadStore } from '../../comments/threads';
import { t, tn } from '../../i18n';
import { basename } from '../../lib/paths';
import { firstLine } from '../../lib/plainText';
import { fileSource } from '../../chat/mentions';
import { useChatPrefs } from '../../chat/prefs';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import AppMenu from '../../ui/AppMenu.vue';
import SendButton from '../../ui/SendButton.vue';
import { takesMessages } from '../messages';
import { answerTexts } from '../readyTexts';
import { aboutTask, useReplyStore } from './reply';
import UnreadMessages from './UnreadMessages.vue';

const props = defineProps<{ task: Task; /** The comments are read beside it. */ besideComments?: boolean }>();
const emit = defineEmits<{ goto: [comment: string] }>();

const replies = useReplyStore();
const prefs = useChatPrefs();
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
const problem = computed(() => {
  if (!isRead.value) return t('This task was cancelled. Retry it to send messages.');
  if (field.value?.problem) return field.value.problem;
  return replies.isBegun(props.task.id) ? '' : t('Enter a message.');
});
// Work that has landed is not changed by a message; what the agent does next lands after it.
const placeholder = computed(() => (props.task.status === 'done' ? t('Ask for more changes') : t('Reply to the agent')));
const counted = computed(() => tn(comments.value.length, '{0} comment', '{0} comments'));
const verb = computed(() => (comments.value.length ? tn(comments.value.length, 'Send with {0} comment', 'Send with {0} comments') : t('Send')));
const places = computed(() => comments.value.map((c) => ({ id: c.id, label: `${basename(c.path)}${c.line ? `:${c.line}` : ''}`, hint: firstLine(c.text), title: c.path })));
defineExpose({ focus: () => field.value?.focus() });
const sending = useAction(() => replies.send(props.task.id), { failed: t('The message was not sent.'), inline: true });
async function send() {
  if (!problem.value) await sending.run();
}
const onKeydown = (e: KeyboardEvent) => prefs.onKey(e, replies.isBegun(props.task.id), send);
</script>

<template>
  <div class="reply">
    <UnreadMessages :task="task" @edit="field?.focus()" />
    <FilesField ref="field" v-model="text" v-model:files="files" :of="task.id" :sources="[fileSource, answerTexts]" kind="reply" label="Message to the agent" :placeholder="placeholder" @keydown="onKeydown">
      <template #with>
        <div v-if="comments.length" class="attached-list" @mousedown.prevent>
          <span class="attached">
            <span v-if="besideComments" class="attached__open"><AppIcon name="chat" :size="14" /> {{ counted }}</span>
            <AppMenu v-else :items="places" label="Attached comments" align="start" button-class="attached__open reach" @select="emit('goto', $event)">
              <AppIcon name="chat" :size="14" /> {{ counted }} <AppIcon class="attached__opens" name="chevron-down" :size="12" />
            </AppMenu>
          </span>
        </div>
      </template>
      <SendButton :label="verb" :disabled="!!problem" :busy="sending.busy()" :title="problem || t('{0} ({1})', { as: 'shortcut' }, verb, prefs.sendKey)" @click="send" />
    </FilesField>
    <p v-if="sending.error.value" class="reply__error" role="alert">{{ sending.error.value }}</p>
    <p v-else-if="!isRead" class="reply__quiet">{{ problem }}</p>
    <p v-if="threads.failed(about)" class="reply__error" role="alert">
      The comments could not be loaded. {{ threads.failed(about) }} <button type="button" class="btn quiet" @click="threads.load(about)">Retry</button>
    </p>
  </div>
</template>

<style scoped>
.reply {
  display: flex;
  flex-direction: column;
  gap: 6px;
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
</style>
