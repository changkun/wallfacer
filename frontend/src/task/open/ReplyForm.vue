<script setup lang="ts">
// The reply to the agent, with the comments on lines that go with it. The same
// reply is written on the overview and beside the changes.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { plural } from '../../lib/format';
import { fileSource } from '../../chat/mentions';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import { hint, matches } from '../../ui/shortcuts';
import { isWorking } from './live';
import { useReplyStore, type LineComment } from './reply';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ goto: [comment: LineComment] }>();

const replies = useReplyStore();
const reply = computed(() => replies.of(props.task.id));
const written = computed(() => reply.value.comments.filter((c) => c.text.trim()));
const text = computed({ get: () => reply.value.text, set: (v) => replies.write(props.task.id, v) });

const problem = computed(() => {
  if (props.task.status === 'waiting') return text.value.trim() || written.value.length ? '' : 'Write something first.';
  return isWorking(props.task)
    ? 'The agent is at work. What you write is kept until it stops, and can be sent then.'
    : 'Only a task that waits takes a reply. What you wrote is kept.';
});
const sending = useAction(() => replies.send(props.task.id), { failed: 'The reply was not sent.', inline: true });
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
    <MarkdownField v-model="text" :rows="2" :sources="[fileSource]" label="Reply to the agent" placeholder="Tell the agent what to change, or answer its question.">
      <button type="button" class="btn sm reply__send" :disabled="!!problem || sending.busy()" :title="problem || hint('submit')" @click="send">
        <AppIcon name="send" :size="12" /> {{ sending.busy() ? 'Sending…' : written.length ? `Send with ${plural(written.length, 'comment')}` : 'Send' }}
      </button>
    </MarkdownField>
    <p v-if="sending.error.value" class="reply__error" role="alert">{{ sending.error.value }}</p>
    <p v-else-if="task.status !== 'waiting'" class="reply__quiet">{{ problem }}</p>
    <ul v-if="reply.comments.length" class="reply__comments" aria-label="Comments that go with the reply">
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
