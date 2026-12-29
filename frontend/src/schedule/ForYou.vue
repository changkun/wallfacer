<script setup lang="ts">
// What the person should look at besides their events. It is not there while there is
// nothing. On a phone, where it is above the agenda, several of a kind are one row that
// opens in its place.
import { ref } from 'vue';
import { PHONE, useMedia } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import ListHead from '../ui/ListHead.vue';
import LoadState from '../ui/LoadState.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { ForYou } from './useForYou';
import ForYouItem from './ForYouItem.vue';

const props = defineProps<{ of: ForYou; now: number }>();
const { day, groups, unread } = props.of;
const phone = useMedia(PHONE);

/** So many of a kind are there at first, so that all kinds are in sight, and one more where that shows all. */
const FIRST = 3;
/** The kinds that are there as a whole. */
const whole = ref<string[]>([]);
const shown = <T>(name: string, items: T[]) => (whole.value.includes(name) || items.length <= FIRST + 1 ? items : items.slice(0, FIRST));
function turn(name: string) {
  whole.value = whole.value.includes(name) ? whole.value.filter((n) => n !== name) : [...whole.value, name];
}
</script>

<template>
  <aside v-if="day.error.value || groups.length || unread.length" class="for-you" :class="{ 'for-you--phone': phone }" aria-label="For you">
    <LoadState :of="day" failed="Your items could not be loaded.">
      <section v-for="{ kind, items } in groups" :key="kind.id" :aria-label="kind.name">
        <button v-if="phone && items.length > 1" type="button" class="for-you__fold" :aria-expanded="whole.includes(kind.name)" @click="turn(kind.name)">
          <ListHead :name="kind.name" :count="items.length" tag="span">
            <StateGlyph v-if="kind.glyph" :glyph="kind.glyph" label="" /><AppIcon v-else name="notes" :size="15" class="for-you__icon" />
          </ListHead>
          <AppIcon :name="whole.includes(kind.name) ? 'chevron-down' : 'chevron-right'" :size="14" class="for-you__icon" />
        </button>
        <ListHead v-else-if="!phone" class="for-you__head" :name="kind.name" :count="items.length" />
        <ul v-if="!phone || items.length === 1 || whole.includes(kind.name)">
          <ForYouItem v-for="item in phone ? items : shown(kind.name, items)" :key="item.workspace + item.path + item.title" :item="item" :kind="kind" :now="now" :short="phone" />
        </ul>
        <button v-if="!phone && shown(kind.name, items).length < items.length" type="button" class="btn quiet" @click="turn(kind.name)">All</button>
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
.for-you--phone {
  gap: 0;
  padding-bottom: 12px;
}
.for-you__head {
  margin-bottom: 4px;
  padding: 0 10px;
}
.for-you ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.for-you__fold {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  min-height: var(--touch);
  padding: 0 10px;
}
.for-you__icon {
  flex: none;
  color: var(--ink-3);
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
