<script setup lang="ts">
// What there is to know about something to do before it becomes a task: what the agent would be
// told, the sentence it is from, and what else can be done with it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { t } from '../i18n';
import { specLink, taskLink } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import CreateButton from './CreateButton.vue';
import type { Proposal } from './server';

const props = defineProps<{ proposal: Proposal; busy: boolean }>();
defineEmits<{ discuss: []; dismiss: []; create: ['task' | 'spec'] }>();
const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();

const same = computed(() => {
  const of = props.proposal.same;
  if (!of) return null;
  if (of.kind === 'spec') return { what: t('spec'), name: of.title || of.id, to: specLink(of.id, of.folder) };
  const task = tasks.find(of.id);
  return { what: t('task'), name: task ? taskName(task) : '', to: task ? taskLink(task.id) : null };
});
const other = computed(() => (props.proposal.kind === 'spec' ? 'task' as const : 'spec' as const));
</script>

<template>
  <div class="proposal">
    <MarkdownText :text="proposal.prompt" />
    <blockquote v-if="proposal.source">“{{ proposal.source }}”</blockquote>
    <p v-if="!proposal.found" class="proposal__doubt"><AppIcon name="alert" :size="12" /> Quote not found in the note</p>
    <p v-if="proposal.task">Its task was deleted or is not visible to you.</p>
    <p v-if="same?.to">A similar {{ same.what }} exists: <RouterLink class="link" :to="same.to">{{ same.name }}</RouterLink></p>
    <p v-else-if="same">A similar {{ same.what }} exists</p>
    <p v-if="workspace.state?.automation.autoimplement && proposal.kind === 'task'">The task may start automatically</p>
    <div class="proposal__actions">
      <button type="button" class="btn quiet at-edge" @click="$emit('discuss')">Discuss</button>
      <CreateButton :kind="other" :disabled="busy" @click="$emit('create', other)" />
      <button type="button" class="btn quiet" :disabled="busy" @click="$emit('dismiss')">Dismiss</button>
    </div>
  </div>
</template>

<style scoped>
.proposal {
  display: grid;
  gap: 6px;
  padding: 0 9px 10px 22px; /* ends where the words of the button above it do */
  color: var(--ink-2);
  font-size: var(--fs-base);
  overflow-wrap: anywhere;
}
p,
blockquote {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.proposal__doubt {
  color: var(--warn-ink);
}
.proposal__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
}
@media (max-width: 860px) {
  .proposal {
    padding-right: 13px;
  }
}
</style>
