<script setup lang="ts">
// What came onto a branch that users do not have yet, the newest first.
import { computed, ref } from 'vue';
import { ago, dateTime, plural } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { releases } from './answer';
import { CHECK, type Repository } from './facts';
import ShippingRow from './ShippingRow.vue';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ repository: Repository }>();
const FEW = 5;
const now = useNow();
const all = ref(false);
const changes = computed(() => (all.value ? props.repository.waiting : props.repository.waiting.slice(0, FEW)));
const rest = computed(() => props.repository.waiting.length - FEW);
const title = computed(() => (props.repository.by_tag ? 'In the next release' : releases(props.repository) ? 'Not released yet' : `On ${props.repository.branch}`));
const NOT_PASSED: Partial<Record<keyof typeof CHECK, string>> = { running: 'Checks run', failed: 'Checks failed', no_result: 'The checks have no result' };
/** Without a host that checks them, the rows have nothing to say about it. */
const checked = computed(() => props.repository.waiting.some((c) => c.checks));
function stateOf(checks: keyof typeof CHECK | undefined) {
  if (!checked.value) return {};
  const { dot, text } = checks ? CHECK[checks] : { dot: 'none' as const, text: 'No checks' };
  return { dot, state: text, fact: checks && NOT_PASSED[checks] };
}
</script>

<template>
  <ShippingSection v-if="changes.length" :title="title">
    <ShippingRow v-for="change in changes" :key="change.commit" v-bind="stateOf(change.checks)" :name="change.title" :to="commitLink(repository.folder, change.commit)" :mark="ago(change.at, now)" :hint="dateTime(change.at, now)" />
    <li v-if="rest > 0"><button type="button" class="btn quiet" @click="all = !all">{{ all ? 'Show fewer' : `Show ${plural(rest, 'more', 'more')}` }}</button></li>
  </ShippingSection>
</template>
