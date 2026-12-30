<script setup lang="ts">
// What concerns a whole state of tasks: how many may be at work, and of those that are done, which
// are shown and putting them away. A phone always has all of them, behind one line.
import { computed } from 'vue';
import { t, tn } from '../i18n';
import { choicesIn } from '../lib/display';
import { workspaceSettings } from '../lib/links';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { useBoardStore } from './board';
import type { Group } from './grouping';
import { FINISHED, type Finished } from './view';

/** A group of the board by status. */
const props = defineProps<{ of: Group }>();
const board = useBoardStore();
const workspace = useOpenWorkspaceStore();

const limit = computed(() => (props.of.id === 'progress' ? workspace.state?.parallel_limit ?? 0 : 0));
// What others have finished is theirs to put away.
const done = computed(() => props.of.shown.flatMap((c) => c.task ?? []));
const archiving = useAction(
  async () => (await call('POST /tasks/archive-done', { body: { ids: done.value.map((t) => t.id) } })).archived,
  {
    failed: t('Some tasks were not archived.'),
    done: (ids) => (ids.length ? tn(ids.length, '{0} task archived.', '{0} tasks archived.') : ''),
    undo: async (ids) => { await call('POST /tasks/unarchive', { body: { ids } }); },
  },
);

const items = computed<MenuItem<Finished | 'archive'>[]>(() => [
  ...choicesIn(FINISHED).map(({ value, label }) => ({ id: value, label, checked: board.view.finished === value })),
  {
    id: 'archive', label: t('Archive'), icon: 'archive', separated: true, disabled: !done.value.length || archiving.busy(),
    hint: board.filtered || board.hidden ? t('Shown tasks only') : undefined,
  },
]);
function choose(id: Finished | 'archive') {
  if (id === 'archive') void archiving.run();
  else board.change({ finished: id });
}
</script>

<template>
  <RouterLink v-if="limit" class="btn quiet" title="Change limit" :to="workspaceSettings()">max {{ limit }}</RouterLink>
  <button v-if="of.id === 'done' && board.onPhone" type="button" class="btn quiet" :disabled="!done.length || archiving.busy()" @click="archiving.run()">{{ board.filtered ? t('Archive shown') : t('Archive all') }}</button>
  <template v-else-if="of.id === 'done'">
    <button v-if="board.hidden" type="button" class="btn quiet" title="Show all" @click="choose('all')">{{ board.hidden }} hidden</button>
    <AppMenu :items="items" label="Finished tasks" button-class="icon-btn sm" @select="choose" />
  </template>
</template>
