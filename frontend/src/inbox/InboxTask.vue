<script setup lang="ts">
// The task that an agent has written for an issue or an error, to be read before the person says
// whether it is one. Another task with the same subject is named.
import type { InboxProposal } from '../api/types.gen';
import { t } from '../i18n';
import { taskLink } from '../lib/links';
import { useOpenPage } from '../stores/openPage';
import { useAction } from '../ui/action';
import MarkdownText from '../ui/MarkdownText.vue';

defineProps<{ task: InboxProposal; workspace: string }>();
const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
</script>

<template>
  <section class="inbox-task" aria-label="Proposed task">
    <h3 class="inbox-task__title">{{ task.title }}</h3>
    <MarkdownText class="inbox-task__text" :text="task.text" />
    <ul v-if="task.done.length" class="inbox-task__done" aria-label="Requirements">
      <li v-for="line in task.done" :key="line">{{ line }}</li>
    </ul>
    <p v-if="task.like" class="inbox-task__like">
      <span>{{ task.same ? t('Same as an existing task:') : t('Related task:') }}</span>
      <button type="button" class="link" @click="opening.run(taskLink(task.like.id), workspace)">{{ task.like.title }}</button>
    </p>
  </section>
</template>

<style scoped>
/* A press in it is none on the row, so that its words can be marked. */
.inbox-task {
  position: relative;
  padding: 9px 13px 10px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  color: var(--ink-2);
  font-size: var(--fs-sm);
  line-height: 1.5;
  overflow-wrap: anywhere;
  cursor: auto;
}
.inbox-task__title {
  margin: 0 0 3px;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.inbox-task__text {
  --code: var(--fs-xs);
  color: inherit;
  font-size: inherit;
  line-height: inherit;
}
.inbox-task__done {
  margin: 6px 0 0;
  padding-left: 16px;
  list-style: disc;
}
.inbox-task__like {
  display: flex;
  flex-wrap: wrap;
  gap: 0 6px;
  margin: 6px 0 0;
}
</style>
