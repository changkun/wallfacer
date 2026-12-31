<script setup lang="ts">
// A comment that somebody wrote on GitHub on a line of a pull request, with what was answered
// there. It stands below the line, and a reply goes to GitHub.
import { computed, ref } from 'vue';
import type { PullComment } from '../api/types.gen';
import CommentFrame from '../comments/CommentFrame.vue';
import SaidHead from '../comments/SaidHead.vue';
import { t } from '../i18n';
import { basename } from '../lib/paths';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import AnswerField from './AnswerField.vue';
import type { LineTalk } from './pullTalk';

const props = defineProps<{ talk: LineTalk }>();
const emit = defineEmits<{ posted: [] }>();

const comment = computed(() => props.talk.comment);
const said = computed((): PullComment[] => {
  const { author, at, comment: { text, url, replies } } = props.talk;
  return [{ author, at, text, url }, ...replies];
});
const unfolded = ref(false);
const answering = ref(false);
</script>

<template>
  <CommentFrame v-model:open="unfolded" :folds="comment.resolved" :who="talk.author" :text="comment.text" :state="t('Resolved')" resolved>
    <div v-for="(c, i) in said" :key="c.url || i">
      <SaidHead :who="c.author" :at="c.at" :to="c.url">
        <button v-if="i === 0 && comment.resolved" type="button" class="icon-btn sm at-end" aria-label="Collapse" title="Collapse" @click="unfolded = false"><AppIcon name="chevron-up" :size="13" /></button>
      </SaidHead>
      <MarkdownText :text="c.text" />
    </div>
    <AnswerField
      v-if="answering" :folder="talk.pull.folder" :number="talk.pull.number" :thread="comment.thread" :label="t('Your reply to the comment on {0}', basename(comment.path))"
      @close="answering = false" @posted="emit('posted')"
    />
    <button v-else type="button" class="btn quiet pull-thread__reply" :aria-label="t('Reply to the comment on {0}', comment.path)" @click="answering = true">Reply</button>
  </CommentFrame>
</template>

<style scoped>
.pull-thread__reply {
  align-self: flex-start;
  margin-left: calc(-1 * var(--beside));
}
.at-end {
  margin-left: auto;
}
</style>
