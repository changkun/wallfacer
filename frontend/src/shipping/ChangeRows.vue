<script setup lang="ts">
// Commits that came onto a branch, the newest first and those of a task as one, with what
// their checks say where something checks them.
import { computed } from 'vue';
import type { ShippingChange } from '../api/types.gen';
import { ago, dateTime, plural } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { CHECK } from './facts';
import { kindName, type HueOfKind } from './kinds';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ changes: ShippingChange[]; folder: string; hueOf: HueOfKind }>();
const now = useNow();
const checked = computed(() => props.changes.some((c) => c.checks));
function stateOf({ checks }: ShippingChange) {
  if (!checked.value) return {};
  const { dot, text } = checks ? CHECK[checks] : { dot: 'none' as const, text: 'No checks' };
  return { dot, state: checks ? `Checks: ${text.toLowerCase()}` : text };
}
</script>

<template>
  <ShippingRow
    v-for="change in changes" :key="change.commit" v-bind="stateOf(change)" :name="change.title" :to="commitLink(folder, change.commit)"
    :hue="hueOf(change.kind)" :kind="kindName(change.kind)" :fact="change.commits > 1 ? plural(change.commits, 'commit') : undefined"
    :person="change.author" :mark="ago(change.at, now)" :hint="dateTime(change.at, now)"
  />
</template>
