<script setup lang="ts">
// One change of the record: what it is, who accepted it and since which release
// users have it. Its page has the rest.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { changeFact, type Change } from './record';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ change: Change; folder: string; /** The page of the repository on the host, or ''. */ url: string }>();

const now = useNow();
const fact = computed(() => changeFact(props.change));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :name="change.title" :to="commitLink(folder, change.commit)"
    :mark="change.pull ? `#${change.pull}` : change.commit.slice(0, 8)" :mark-href="change.pull && url ? `${url}/pull/${change.pull}` : undefined"
    :fact="fact.text" :hint="dateTime(change.at, now)"
  >
    <span class="record-row__when" :title="dateTime(change.at, now)">{{ change.release || 'Not released' }} · {{ ago(change.at, now) }}</span>
  </ShippingRow>
</template>

<style scoped>
.record-row__when {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
