<script setup lang="ts">
// What concerns a whole state of tasks: how many may be at work, and putting away what is done.
import { computed } from 'vue';
import { plural } from '../lib/format';
import { workspaceSettings } from '../lib/links';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import { useBoardStore } from './board';
import type { Group } from './grouping';

const props = defineProps<{ of: Group }>();
const board = useBoardStore();
const workspace = useOpenWorkspaceStore();

const limit = computed(() => (props.of.id === 'progress' ? workspace.state?.parallel_limit ?? 0 : 0));
// What others have finished is theirs to put away.
const done = computed(() => (props.of.id === 'done' ? props.of.shown.flatMap((c) => c.task ?? []) : []));
const archiving = useAction(
  async () => (await call('POST /tasks/archive-done', { body: { ids: done.value.map((t) => t.id) } })).archived,
  {
    failed: 'Some tasks were not archived.',
    done: (ids) => (ids.length ? `${plural(ids.length, 'task')} archived.` : ''),
    undo: async (ids) => { await call('POST /tasks/unarchive', { body: { ids } }); },
  },
);
</script>

<template>
  <RouterLink v-if="limit" class="btn quiet" title="Change how many tasks can run at the same time" :to="workspaceSettings()">max {{ limit }}</RouterLink>
  <button v-if="done.length" type="button" class="btn quiet" :disabled="archiving.busy()" title="Move these tasks to the archive" @click="archiving.run()">{{ board.filtered ? 'Archive shown' : 'Archive all' }}</button>
</template>
