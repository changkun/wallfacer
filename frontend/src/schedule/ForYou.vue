<script setup lang="ts">
// What the person should look at besides their events, over all their workspaces. It is
// not there while there is nothing.
import { computed, ref } from 'vue';
import { ago, dateTime } from '../lib/format';
import { call } from '../stores/call';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';

defineProps<{ now: number }>();

const EVERY_MS = 60_000;
/** So many of a group are there at first, so that all groups are in sight. */
const FIRST = 3;

const workspaces = useWorkspacesStore();
const day = useResource((signal) => call('GET /api/day', { signal }));
useWhileSeen(day.reload, EVERY_MS);

const groups = computed(() => ([
  { name: 'Waiting for you', icon: 'alert', items: day.data.value?.waiting ?? [] },
  { name: 'Proposals', icon: 'notes', items: day.data.value?.to_decide ?? [] },
  { name: 'Merged since yesterday', icon: 'check', items: day.data.value?.landed ?? [] },
] as const).filter(({ items }) => items.length));
/** The groups that are there as a whole. */
const whole = ref<string[]>([]);
const shown = <T>(name: string, items: T[]) => (whole.value.includes(name) ? items : items.slice(0, FIRST));

const several = computed(() => workspaces.workspaces.length > 1);
/** The reason, unless it is only what the group is called. */
const facts = (group: string, text: string, workspace: string) => [text !== group && text, several.value && workspaces.nameOf(workspace)].filter(Boolean).join(' · ');
const unread = computed(() => (day.data.value?.unread ?? []).map((id) => workspaces.nameOf(id) || 'a workspace'));

const opening = useAction(useOpenPage(), { failed: 'The page was not opened.' });
</script>

<template>
  <!-- The agenda beside it says that the page is loading. -->
  <aside v-if="day.error.value || groups.length || unread.length" class="for-you" aria-label="For you">
    <LoadState :of="day" failed="Your items could not be loaded.">
      <section v-for="{ name, icon, items } in groups" :key="name" :aria-label="name">
        <h2 class="for-you__name">{{ name }} <span>{{ items.length }}</span></h2>
        <ul class="for-you__list">
          <li v-for="{ workspace, title, text, path, at } in shown(name, items)" :key="workspace + path + title">
            <button type="button" class="for-you__open" @click="opening.run(path, workspace)">
              <AppIcon class="for-you__mark" :class="icon" :name="icon" :size="13" />
              <span class="for-you__title">{{ title }}</span>
              <span class="for-you__when" :title="dateTime(at, now)">{{ ago(at, now) }}</span>
              <span v-if="facts(name, text, workspace)" class="for-you__facts">{{ facts(name, text, workspace) }}</span>
            </button>
          </li>
        </ul>
        <button v-if="shown(name, items).length < items.length" type="button" class="btn quiet" @click="whole.push(name)">Show all {{ items.length }}</button>
      </section>
      <p v-if="unread.length" class="for-you__unread" role="status">
        <AppIcon name="alert" :size="13" /> <span>Items from {{ unread.join(', ') }} could not be loaded.</span>
      </p>
    </LoadState>
  </aside>
</template>

<style scoped>
.for-you {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.for-you__name {
  margin: 0 0 4px;
  padding: 0 10px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.for-you__name > span {
  margin-left: 4px;
  font-weight: 400;
  color: var(--ink-3);
}
.for-you__list {
  margin: 0;
  padding: 0;
  list-style: none;
}
.for-you__open {
  display: grid;
  grid-template-columns: 13px 1fr auto;
  align-items: center;
  column-gap: 10px;
  width: 100%;
  min-height: var(--touch);
  padding: 5px 10px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.for-you__open:hover {
  background: var(--bg-hover);
}
.for-you__mark {
  color: var(--ink-3);
}
.for-you__mark.alert {
  color: var(--warn-ink);
}
.for-you__mark.check {
  color: var(--ok);
}
.for-you__title,
.for-you__facts {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.for-you__title {
  font-size: var(--fs-base);
}
.for-you__when,
.for-you__facts {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.for-you__facts {
  grid-column: 2 / -1;
}
.for-you__unread {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 0 10px;
  font-size: var(--fs-sm);
  line-height: 1.45;
  color: var(--ink-3);
}
.for-you__unread > svg {
  flex: none;
  color: var(--warn-ink);
}
</style>
