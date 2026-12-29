<script setup lang="ts">
// What of a repository no release has yet: the pull requests on their way to the branch, and
// the commits that are on it, the newest first.
import { computed, ref, watch } from 'vue';
import type { ShippingChanges } from '../api/types.gen';
import { plural } from '../lib/format';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AboveCommits from './AboveCommits.vue';
import ChangeRows from './ChangeRows.vue';
import type { Page, Repository } from './facts';
import { huesOf } from './kinds';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; repository: Repository }>();
defineEmits<{ changed: [] }>();

const AT_ONCE = 30;
const works = computed(() => onItsWay(props.page, props.repository.folder));

// The page has the newest changes, and the server gives the rest in parts.
const rest = ref<ShippingChanges[]>([]);
const asMany = ref(AT_ONCE);
watch(() => props.repository.folder, () => { asMany.value = AT_ONCE; });
watch(() => props.repository.waiting[0]?.commit, () => { rest.value = []; });
const all = computed(() => [...props.repository.waiting, ...rest.value.flatMap((r) => r.changes)]);
const shown = computed(() => all.value.slice(0, asMany.value));
const commitsOf = (changes: Repository['waiting']) => changes.reduce((n, c) => n + c.commits, 0);
const left = computed(() => props.repository.waiting_total - commitsOf(shown.value));
const next = computed(() => rest.value.at(-1)?.next ?? commitsOf(props.repository.waiting));

const loading = useAction(async () => {
  const from = next.value;
  const part = await call('GET /shipping/changes', { query: { folder: props.repository.folder, after: String(from) } });
  if (next.value === from) rest.value = [...rest.value, part]; // nothing came onto the branch meanwhile
}, { failed: 'The commits could not be loaded.' });
async function showMore() {
  if (asMany.value + AT_ONCE > all.value.length && next.value && commitsOf(all.value) < props.repository.waiting_total) await loading.run();
  asMany.value += AT_ONCE;
}
const hueOf = computed(() => huesOf(props.repository));
</script>

<template>
  <AboveCommits :page="page" :repository="repository" @changed="$emit('changed')" />
  <ShippingSection v-if="shown.length" title="Commits" :bare="!works.own.length && !works.others.length">
    <ChangeRows :changes="shown" :folder="repository.folder" :hue-of="hueOf" />
  </ShippingSection>
  <button v-if="shown.length && left > 0" type="button" class="btn quiet at-edge unreleased__more" :disabled="loading.busy()" @click="showMore">Show more <span>{{ plural(left, 'commit') }} left</span></button>
</template>

<style scoped>
.unreleased__more {
  margin-top: 8px;
}
.unreleased__more > span {
  color: var(--ink-3);
}
</style>
