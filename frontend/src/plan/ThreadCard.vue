<script setup lang="ts">
// A thread of comments: closed, who started it and how it starts; open, all of
// it, with an answer to write.
import { computed } from 'vue';
import type { SpecCommentThread } from '../api/types';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useAuthStore } from '../stores/auth';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import CommentForm from './CommentForm.vue';
import { useCommentStore } from './comments';
import { conversation, initials, isResolved } from './threads';

const props = defineProps<{ thread: SpecCommentThread; open: boolean }>();
const emit = defineEmits<{ toggle: [] }>();

const auth = useAuthStore();
const comments = useCommentStore();
const now = useNow();

const said = computed(() => conversation(props.thread));
const resolved = computed(() => isResolved(props.thread));

// The server knows the others only by an ID, so theirs is shown short.
const isMe = (id: string) => !!id && auth.me?.principal_id === id;
const nameOf = (id: string) => (isMe(id) ? auth.me?.display_name || auth.me?.name || 'You' : `Person ${id.slice(0, 6)}`);

const settle = useAction(() => comments.file(props.thread, resolved.value ? 'reopen' : 'resolve'), {
  failed: 'The thread was not changed.',
});
</script>

<template>
  <article class="thread" :class="{ 'is-open': open, 'is-resolved': resolved }">
    <button type="button" class="thread__head" :aria-expanded="open" @click="emit('toggle')">
      <span class="thread__face" :class="{ 'is-me': isMe(thread.author_sub) }" aria-hidden="true">{{ initials(nameOf(thread.author_sub)) }}</span>
      <span class="thread__who">{{ nameOf(thread.author_sub) }}</span>
      <span v-if="resolved" class="thread__note">Resolved</span>
      <span v-if="!open && said.length > 1" class="thread__note" :title="`${said.length} comments`">{{ said.length }}</span>
      <AppIcon name="chevron-down" :size="12" />
    </button>
    <p v-if="!open" class="thread__start" @click="emit('toggle')">{{ said[0]?.body }}</p>
    <template v-else>
      <div v-for="(comment, i) in said" :key="comment.id" class="thread__said">
        <p v-if="i > 0" class="thread__who">{{ nameOf(comment.author_sub) }}</p>
        <MarkdownText :text="comment.body" />
        <time :datetime="comment.created_at" :title="dateTime(comment.created_at, now)">{{ ago(comment.created_at, now) }}</time>
      </div>
      <CommentForm label="Answer" :send="(text) => comments.reply(thread, text)" />
      <button type="button" class="btn sm ghost" :disabled="settle.busy()" @click="settle.run()">{{ resolved ? 'Open again' : 'Resolve' }}</button>
    </template>
  </article>
</template>

<style scoped>
.thread {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding: 8px 10px;
  border: 1px solid var(--rule);
  border-radius: var(--r-md);
  background: var(--bg-card);
  font-size: var(--fs-base);
}
.thread.is-open {
  border-color: var(--accent-line);
}
.thread.is-resolved:not(.is-open) {
  background: var(--bg-sunk);
}
.thread__head {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink-3);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.thread__face {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--tint-neutral);
  color: var(--ink-2);
  font-size: var(--fs-9);
  font-weight: 600;
}
.thread__face.is-me {
  background: var(--accent-soft);
  color: var(--accent-ink);
}
.thread__who {
  flex: 1;
  min-width: 0;
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ink);
  font-weight: 600;
}
.thread__note {
  font-size: var(--fs-10);
}
.is-open .thread__head svg {
  transform: rotate(180deg);
}
.thread__start {
  display: -webkit-box;
  margin: 0;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--ink-2);
  line-height: 1.4;
  cursor: pointer;
}
.thread__said {
  padding-bottom: 6px;
  border-bottom: 1px solid var(--rule);
  overflow-wrap: anywhere;
}
.thread__said time {
  font-size: var(--fs-10);
  color: var(--ink-3);
}
.thread > .btn {
  align-self: flex-start;
}
</style>
