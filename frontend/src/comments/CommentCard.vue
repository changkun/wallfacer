<script setup lang="ts">
// A comment on lines of a file, and what was answered. One that is resolved is a row, which
// opens with a press; where there is little room, all are.
import { computed, ref } from 'vue';
import type { ThreadComment } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { plainText } from '../lib/plainText';
import { useNow } from '../lib/useNow';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import CommentForm from './CommentForm.vue';
import { useGiving } from './giving';
import ReceiverLink from './ReceiverLink.vue';
import { ownUnsent, useThreadStore, type Thread } from './threads';

const props = defineProps<{
  /** What the comments are about, as the store names it. */
  about: string;
  thread: Thread;
  /** Nobody reads what is added. */
  closed?: boolean;
  row?: boolean;
  /** What else there is to know of it. */
  note?: string;
}>();
const unfolded = defineModel<boolean>('open', { default: false });

const threads = useThreadStore();
const now = useNow();
const resolved = computed(() => props.thread.state === 'resolved');
const folds = computed(() => props.row || resolved.value);
const unmerged = computed(() => threads.unmergedOf(props.thread));
const first = computed(() => props.thread.said[0]);
const byOther = computed(() => (first.value?.person ? threads.authorOf(first.value) : ''));

/** The comment that is being changed, or "answer". */
const writing = ref('');
const text = ref('');
function write(what: string, words = '') {
  text.value = words;
  writing.value = what;
}
/** An agent or a team has got the others, and what they were told does not change. */
const changeable = (c: ThreadComment, i: number) => !props.closed && !props.thread.shared && !c.agent && i >= props.thread.sent;
/** Only others have said something new, so it does not go with what the person sends. */
const forPeople = computed(() => props.thread.state === 'open' && !ownUnsent([props.thread]).length);

/** What others of a team say is often meant for people, so an agent gets it only when the person ticks it. */
const othersSaid = computed(() => props.thread.said.some((c) => c.person));
const give = useGiving();
async function answer(words: string, atOnce: boolean) {
  const { about, thread } = props;
  await threads.say(about, thread.id, words);
  if (atOnce) give(about, thread.id);
}

const removing = useAction((c: ThreadComment) => threads.rewrite(props.about, props.thread.id, c.id, ''), { failed: t('The comment was not removed.') });
const settling = useAction(() => threads.resolve(props.about, props.thread.id, !resolved.value), { failed: t('The comment was not changed.') });
const sending = useAction(() => threads.send([props.thread.id]), { failed: t('The comment was not sent.') });
async function settle() {
  if (await settling.run()) unfolded.value = false;
}
</script>

<template>
  <article class="comment">
    <button v-if="folds && !unfolded" type="button" class="comment__row" aria-expanded="false" @click="unfolded = true">
      <span v-if="byOther" class="comment__quiet">{{ byOther }}</span>
      <span class="comment__first" :class="{ 'is-done': resolved }" :title="plainText(first?.text)">{{ plainText(first?.text) }}</span>
      <span class="comment__quiet">{{ threads.stateOf(thread) }}</span>
    </button>
    <template v-else>
      <div v-for="(c, i) in thread.said" :key="c.id" class="comment__said">
        <CommentForm
          v-if="writing === c.id" v-model="text" label="Comment" verb="Save" undo="Cancel"
          :send="(words) => threads.rewrite(about, thread.id, c.id, words)" @sent="writing = ''" @undo="writing = ''"
        >
          <button type="button" class="btn quiet danger" :disabled="removing.busy()" @click="removing.run(c)">Remove</button>
        </CommentForm>
        <template v-else>
          <p class="comment__head">
            <span class="comment__who">{{ threads.authorOf(c) }}</span>
            <time class="comment__quiet" :datetime="c.at" :title="dateTime(c.at, now)">{{ ago(c.at, now) }}</time>
            <span v-if="i === thread.said.length - 1" class="comment__quiet comment__state">
              <ReceiverLink v-if="thread.state === 'given' && thread.receiver?.id" :to="thread.receiver">{{ threads.stateOf(thread) }}</ReceiverLink>
              <ReceiverLink v-else-if="unmerged" :to="{ kind: 'task', id: unmerged.id, name: taskName(unmerged) }">Not merged</ReceiverLink>
              <template v-else-if="thread.state !== 'answered'">{{ threads.stateOf(thread) }}</template>
            </span>
            <button v-if="i === 0 && folds" type="button" class="icon-btn sm" aria-label="Collapse" title="Collapse" @click="unfolded = false"><AppIcon name="chevron-up" :size="13" /></button>
            <button v-if="changeable(c, i)" type="button" class="icon-btn sm" aria-label="Edit comment" title="Edit comment" @click="write(c.id, c.text)"><AppIcon name="edit" :size="13" /></button>
          </p>
          <MarkdownText v-if="c.text" typed :text="c.text" />
          <p v-else class="comment__quiet">No reply from the agent</p>
        </template>
      </div>
      <p v-if="note" class="comment__quiet comment__note">{{ note }}</p>
      <CommentForm
        v-if="writing === 'answer'" v-model="text" label="Reply" verb="Reply" undo="Cancel"
        agent :unticked="othersSaid" :send="answer" @sent="writing = ''" @undo="writing = ''"
      />
      <div v-else-if="thread.state !== 'open' || thread.shared" class="comment__actions">
        <button v-if="!closed" type="button" class="btn quiet" @click="write('answer')">Reply</button>
        <button type="button" class="btn quiet" :disabled="settling.busy()" @click="settle">{{ resolved ? t('Reopen') : t('Resolve') }}</button>
        <button v-if="forPeople" type="button" class="btn quiet" aria-label="Send to agent" title="Send to agent" :disabled="sending.busy()" @click="sending.run()">Send</button>
      </div>
    </template>
  </article>
</template>

<style scoped>
.comment {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 12px 8px 16px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-float);
  background: var(--bg-card);
  font: var(--fs-base) / 1.5 var(--font-sans);
  overflow-wrap: anywhere;
}
.comment + .comment,
.comment + .comment-form {
  margin-top: 6px;
}
.comment__row {
  min-height: var(--touch);
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin: -8px -12px -8px -16px;
  padding: 6px 16px;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.comment__first {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.comment__first.is-done {
  color: var(--ink-3);
}
.comment__said p,
.comment__note {
  margin: 0;
}
.comment__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
}
.comment__who {
  font-weight: var(--fw-medium);
}
.comment__quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.comment__state {
  margin-left: auto;
}
.comment__actions {
  display: flex;
  gap: 4px;
  margin-left: calc(-1 * var(--beside));
}
</style>
