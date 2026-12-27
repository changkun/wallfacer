<script setup lang="ts">
// A comment on lines of a file, and what was answered. One that is resolved is a row, which
// opens with a press.
import { computed, ref } from 'vue';
import type { ThreadComment } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { COMMENT_STATE } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import CommentForm from './CommentForm.vue';
import { useThreadStore, type Thread } from './threads';

const props = defineProps<{
  /** What the comments are about, as the store names it. */
  about: string;
  thread: Thread;
  /** Nobody reads what is added. */
  closed?: boolean;
}>();

const threads = useThreadStore();
const now = useNow();
const resolved = computed(() => props.thread.state === 'resolved');
const unfolded = ref(false);

/** The comment that is being changed, or "answer". */
const writing = ref('');
const text = ref('');
function write(what: string, words = '') {
  text.value = words;
  writing.value = what;
}
/** An agent has got the others, and what it was told does not change. */
const changeable = (c: ThreadComment, i: number) => !props.closed && !c.agent && i >= props.thread.sent;

const removing = useAction((c: ThreadComment) => threads.rewrite(props.about, props.thread.id, c.id, ''), { failed: 'The comment was not removed.' });
const settling = useAction(() => threads.resolve(props.about, props.thread.id, !resolved.value), { failed: 'The comment was not changed.' });
async function settle() {
  if (await settling.run()) unfolded.value = false;
}
</script>

<template>
  <article class="comment">
    <button v-if="resolved && !unfolded" type="button" class="comment__row" aria-expanded="false" @click="unfolded = true">
      <span class="comment__quiet">{{ COMMENT_STATE.resolved }}</span>
      <span class="comment__first">{{ thread.said[0]?.text.split('\n')[0] }}</span>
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
            <span class="comment__who">{{ c.agent ? 'Agent' : 'You' }}</span>
            <time class="comment__quiet" :datetime="c.at" :title="dateTime(c.at, now)">{{ ago(c.at, now) }}</time>
            <span v-if="i === thread.said.length - 1" class="comment__quiet comment__state">{{ COMMENT_STATE[thread.state] }}</span>
            <button v-if="changeable(c, i)" type="button" class="icon-btn sm" aria-label="Change the comment" title="Change the comment" @click="write(c.id, c.text)"><AppIcon name="edit" :size="13" /></button>
          </p>
          <MarkdownText v-if="c.text" typed :text="c.text" />
          <p v-else class="comment__quiet">Finished without a word about it</p>
        </template>
      </div>
      <CommentForm
        v-if="writing === 'answer'" v-model="text" label="Answer" verb="Comment" undo="Cancel"
        :send="(words) => threads.say(about, thread.id, words)" @sent="writing = ''" @undo="writing = ''"
      />
      <div v-else-if="thread.state !== 'open'" class="comment__actions">
        <button v-if="!closed" type="button" class="btn quiet" @click="write('answer')">Answer</button>
        <button type="button" class="btn quiet" :disabled="settling.busy()" @click="settle">{{ resolved ? 'Open again' : 'Resolve' }}</button>
      </div>
    </template>
  </article>
</template>

<style scoped>
.comment {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 8px 8px 12px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  font: var(--fs-base) / 1.5 var(--font-sans);
  overflow-wrap: anywhere;
}
.comment + .comment,
.comment + .comment-form {
  margin-top: 6px;
}
.comment__row {
  display: flex;
  gap: 10px;
  margin: -8px -8px -8px -12px;
  padding: 6px 12px;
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
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.comment__said p {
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
  margin-left: -8px;
}
</style>
