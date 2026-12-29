<script setup lang="ts">
// A task, a note or a repository that the person should look at, in one line: its state, its
// name, why it is here and since when. A press opens it in its workspace.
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

const props = defineProps<{ item: Day['waiting'][number]; kind: Kind; now: number; /** Without the time, for which a phone has no room. */ short: boolean }>();
const workspaces = useWorkspacesStore();
const failed = computed(() => props.kind.id === 'waiting' && props.item.task?.status === 'failed');
const turnsAlone = computed(() => workspaces.workspaces.find((w) => w.id === props.item.workspace)?.turns_alone ?? 0);
const reason = computed(() => (props.item.task ? reasonOf(props.item.task, props.now, turnsAlone.value).text : props.item.text));
const workspace = computed(() => (workspaces.workspaces.length > 1 ? workspaces.nameOf(props.item.workspace) : ''));
const facts = computed(() => [reason.value, workspace.value, props.short ? '' : ago(props.item.at, props.now)].filter(Boolean).join(' · '));

const opening = useAction(useOpenPage(), { failed: 'The page was not opened.' });
</script>

<template>
  <li>
    <button type="button" class="list-row" @click="opening.run(item.path, item.workspace)">
      <StateGlyph v-if="kind.glyph" :glyph="failed ? 'failed' : kind.glyph" label="" />
      <AppIcon v-else name="notes" />
      <span class="list-row__name">{{ item.title }}</span>
      <span v-if="facts" class="list-row__beside" :title="dateTime(item.at, now)">{{ facts }}</span>
    </button>
  </li>
</template>
