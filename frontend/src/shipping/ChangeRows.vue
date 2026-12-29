<script setup lang="ts">
// What came onto a branch, the newest first, each as one line that opens it. A line has a word
// only for what the change lacks, and a mark only for checks that have not passed.
import { computed } from 'vue';
import type { ShippingChange } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import { CHECK, GLYPH_OF } from './facts';
import { gapsOf, titleOf, whoOf } from './record';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ changes: ShippingChange[]; folder: string; /** The page of the repository on the host, or ''. */ url: string }>();
const now = useNow();
const gaps = computed(() => gapsOf(props.changes));
/** Where one person does everything, nobody has to be told apart. */
const several = computed(() => new Set(props.changes.map((c) => whoOf(c).person)).size > 1);
const checks = (c: ShippingChange) => (c.checks === 'failed' || c.checks === 'running' ? CHECK[c.checks] : undefined);
</script>

<template>
  <ShippingRow
    v-for="change in changes" :key="change.commit" :name="titleOf(change)" :to="commitLink(folder, change.commit)"
    :fact="gaps(change).text" :lacks="gaps(change).apart" :person="several ? whoOf(change).person : undefined" :who="whoOf(change).text"
    :mark="ago(change.at, now)" :hint="dateTime(change.at, now)"
  >
    <template v-if="checks(change) || change.pull" #default>
      <span class="change-row">
        <StateGlyph v-if="checks(change)" :glyph="GLYPH_OF[checks(change)!.dot]" :label="`Checks: ${checks(change)!.text.toLowerCase()}`" />
        <a v-if="change.pull && url" class="reach" :href="`${url}/pull/${change.pull}`" target="_blank" rel="noopener" :aria-label="`#${change.pull} on GitHub`">#{{ change.pull }}</a>
        <span v-else-if="change.pull">#{{ change.pull }}</span>
      </span>
    </template>
  </ShippingRow>
</template>

<style scoped>
.change-row {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.change-row a {
  color: inherit;
  text-decoration: none;
}
.change-row a:hover {
  color: var(--ink);
  text-decoration: underline;
}
</style>
