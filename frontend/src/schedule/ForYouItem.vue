<script setup lang="ts">
// A task, a note or a repository that the person should look at: its state, its name, why it
// is here and since when. A press opens it in its workspace. In a narrow window it is one
// line, with the reason in place of the time.
import { computed } from 'vue';
import type { Day } from '../api/types';
import { ago, dateTime } from '../lib/format';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { reasonOf } from '../task/now';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { Kind } from './useForYou';

const props = defineProps<{ item: Day['waiting'][number]; kind: Kind; now: number; /** On one line. */ short: boolean }>();
const workspaces = useWorkspacesStore();
const failed = computed(() => props.kind.id === 'waiting' && props.item.task?.status === 'failed');
const turnsAlone = computed(() => workspaces.workspaces.find((w) => w.id === props.item.workspace)?.turns_alone ?? 0);
const reason = computed(() => (props.item.task ? reasonOf(props.item.task, props.now, turnsAlone.value).text : props.item.text));
const workspace = computed(() => (workspaces.workspaces.length > 1 ? workspaces.nameOf(props.item.workspace) : ''));
const facts = computed(() => [reason.value, workspace.value].filter(Boolean).join(' · '));

const opening = useAction(useOpenPage(), { failed: 'The page was not opened.' });
</script>

<template>
  <li>
    <button type="button" class="for-you-item" @click="opening.run(item.path, item.workspace)">
      <StateGlyph v-if="kind.glyph" :glyph="failed ? 'failed' : kind.glyph" label="" />
      <AppIcon v-else name="notes" :size="15" class="for-you-item__icon" />
      <span class="for-you-item__title">{{ item.title }}</span>
      <template v-if="short"><span v-if="facts" class="for-you-item__beside">{{ facts }}</span></template>
      <template v-else>
        <span class="for-you-item__when" :title="dateTime(item.at, now)">{{ ago(item.at, now) }}</span>
        <span v-if="facts" class="for-you-item__facts">{{ facts }}</span>
      </template>
    </button>
  </li>
</template>

<style scoped>
.for-you-item {
  display: grid;
  grid-template-columns: 16px minmax(0, 1fr) auto;
  align-items: center;
  column-gap: 10px;
  width: 100%;
  min-height: var(--touch);
  padding: 5px 10px;
  border-radius: var(--r-sm);
  color: var(--ink);
  text-align: left;
}
.for-you-item:hover {
  background: var(--bg-hover);
}
.for-you-item__icon {
  color: var(--ink-3);
}
.for-you-item > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.for-you-item__title {
  font-size: var(--fs-base);
}
.for-you-item__when,
.for-you-item__beside,
.for-you-item__facts {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.for-you-item__beside {
  max-width: 44vw;
}
.for-you-item__facts {
  grid-column: 2 / -1;
}
</style>
