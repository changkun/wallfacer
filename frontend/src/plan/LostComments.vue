<script setup lang="ts">
// The threads whose lines are no longer in their spec, for a person to file
// away one by one.
import { RouterLink } from 'vue-router';
import type { SpecCommentThread } from '../api/types';
import { useSpecStore } from '../stores/specs';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useCommentStore } from './comments';
import { nameOf } from './specStatus';
import { conversation } from './threads';
import { useSpecLink } from './useSpecLink';

defineProps<{ open: boolean; threads: SpecCommentThread[] }>();
const emit = defineEmits<{ close: [] }>();

const specs = useSpecStore();
const comments = useCommentStore();
const link = useSpecLink();
const file = useAction((thread: SpecCommentThread, op: 'resolve' | 'outdated') => comments.file(thread, op), {
  failed: 'The thread was not changed.', key: (thread) => thread.id,
});
const title = (path: string) => {
  const spec = specs.find(path);
  return spec ? nameOf(spec) : path;
};
</script>

<template>
  <AppDialog :open="open" title="Comments without a place" description="The lines they were written about are not in your copy of the spec." size="wide" @close="emit('close')">
    <p v-if="!threads.length" class="lost__none">None are left.</p>
    <ul class="lost">
      <li v-for="thread in threads" :key="thread.id">
        <RouterLink class="link" :to="link(thread.spec_path)" @click="emit('close')">{{ title(thread.spec_path) }}</RouterLink>
        <blockquote v-if="thread.anchor.exact_text">{{ thread.anchor.exact_text }}</blockquote>
        <p v-if="thread.anchor.section_path?.length" class="lost__where">Under “{{ thread.anchor.section_path.join(' › ') }}”</p>
        <p>{{ conversation(thread)[0]?.body }}</p>
        <div>
          <button type="button" class="btn sm ghost" :disabled="file.busy(thread.id)" @click="file.run(thread, 'resolve')">Resolve</button>
          <button type="button" class="btn sm ghost" :disabled="file.busy(thread.id)" title="File it away without an answer" @click="file.run(thread, 'outdated')">No longer relevant</button>
        </div>
      </li>
    </ul>
  </AppDialog>
</template>

<style scoped>
.lost {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.lost li {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 10px 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-md);
}
.lost p {
  margin: 0;
  overflow-wrap: anywhere;
}
.lost blockquote {
  align-self: stretch;
  margin: 0;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.lost__where,
.lost__none {
  color: var(--ink-3);
}
.lost li div {
  display: flex;
  gap: 6px;
}
</style>
