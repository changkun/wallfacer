<script setup lang="ts">
// What the person should look at besides their events, above the agenda. Several of a kind are
// one row that opens in its place, so that the events stay in sight. It is not there while there
// is nothing.
import { ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { ForYou } from './useForYou';
import ForYouItem from './ForYouItem.vue';

const props = defineProps<{ of: ForYou; now: number; /** An item has its reason alone beside its name. */ short: boolean }>();
const { day, groups, unread } = props.of;

/** The kinds that are open. */
const open = ref<string[]>([]);
function turn(name: string) {
  open.value = open.value.includes(name) ? open.value.filter((n) => n !== name) : [...open.value, name];
}
</script>

<template>
  <aside v-if="day.error.value || groups.length || unread.length" class="for-you" aria-label="For you">
    <LoadState :of="day" failed="Your items could not be loaded.">
      <section v-for="{ kind, items } in groups" :key="kind.id" class="list-rows" :aria-label="kind.name">
        <button v-if="items.length > 1" type="button" class="list-row" :aria-expanded="open.includes(kind.name)" @click="turn(kind.name)">
          <StateGlyph v-if="kind.glyph" :glyph="kind.glyph" label="" /><AppIcon v-else name="notes" />
          <span class="for-you__name">{{ kind.name }}</span>
          <span class="for-you__count">{{ items.length }}</span>
          <AppIcon :name="open.includes(kind.name) ? 'chevron-down' : 'chevron-right'" :size="14" />
        </button>
        <ul v-if="items.length === 1 || open.includes(kind.name)" :class="{ 'for-you__open': items.length > 1 }">
          <ForYouItem v-for="item in items" :key="item.workspace + item.path + item.title" :item="item" :kind="kind" :now="now" :short="short" />
        </ul>
      </section>
      <p v-if="unread.length" class="for-you__unread" role="status">
        <AppIcon name="alert" :size="14" /> <span>Items from {{ unread.join(', ') }} could not be loaded.</span>
      </p>
    </LoadState>
  </aside>
</template>

<style scoped>
.for-you {
  margin-bottom: 20px;
}
.for-you ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
/* Those of a kind stand under its name. */
.for-you .for-you__open {
  padding-left: calc(16px + var(--gap-inline));
}
.for-you__name {
  font-weight: var(--fw-medium);
}
.for-you__count {
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.for-you__unread {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-height: var(--h-control);
  margin: 0;
  color: var(--ink-3);
}
.for-you__unread > svg {
  flex: none;
  color: var(--warn-ink);
}
</style>
