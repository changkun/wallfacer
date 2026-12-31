<script setup lang="ts">
// What came onto a branch, the newest first, each as one line that opens it. A line has a word
// only for what the change lacks, and a state only for checks that have not passed.
import { computed } from 'vue';
import type { ShippingChange } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import type { Fact } from './facts';
import { gapsOf, whoOf } from './record';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ changes: ShippingChange[]; folder: string; /** The page of the repository on the host, or ''. */ url: string }>();
const now = useNow();
const gaps = computed(() => gapsOf(props.changes));
/** Where one person does everything, nobody has to be told apart. */
const several = computed(() => new Set(props.changes.map((c) => whoOf(c).person)).size > 1);
const checks = (c: ShippingChange): Fact | undefined => (c.checks === 'failed' ? { dot: 'err', text: t('Checks: failed') } : c.checks === 'running' ? { dot: 'run', text: t('Checks: running') } : undefined);
</script>

<template>
  <ShippingRow
    v-for="change in changes" :key="change.commit" icon="commit" :dot="checks(change)?.dot" :state="checks(change)?.text"
    :name="change.title" :to="commitLink(folder, change.commit)"
    :fact="gaps(change).text" :lacks="gaps(change).apart" :person="several ? whoOf(change).person : undefined" :who="whoOf(change).text"
    :mark="ago(change.at, now)" :hint="dateTime(change.at, now)"
  >
    <template v-if="change.pull" #beside>
      <a v-if="url" class="reach change-row__pull" :href="`${url}/pull/${change.pull}`" target="_blank" rel="noopener" :aria-label="t('Pull request #{0} on GitHub', change.pull)">#{{ change.pull }}</a>
      <template v-else>#{{ change.pull }}</template>
    </template>
  </ShippingRow>
</template>

<style scoped>
.change-row__pull {
  color: inherit;
  text-decoration: none;
}
.change-row__pull:hover {
  color: var(--ink);
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
