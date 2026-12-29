<script setup lang="ts">
// What of a repository no release has yet: the pull requests on their way to the branch, and
// the commits that are on it, the newest first.
import { computed, ref, watch } from 'vue';
import type { ShippingChanges } from '../api/types.gen';
import { plural } from '../lib/format';
import type { State } from '../production/production';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AboveCommits from './AboveCommits.vue';
import ChangeRows from './ChangeRows.vue';
import type { Page, Repository } from './facts';
import { huesOf } from './kinds';
import { onItsWay } from './needs';
import { commitsOf } from './release';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; production?: State; repository: Repository }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const AT_ONCE = 30;
const above = computed(() => onItsWay(props.page, props.production, props.repository.folder).any);

// The page has the newest changes, and the server gives the rest in parts.
const rest = ref<ShippingChanges[]>([]);
const asMany = ref(AT_ONCE);
watch(() => props.repository.folder, () => { asMany.value = AT_ONCE; });
watch(() => props.repository.waiting[0]?.commit, () => { rest.value = []; });
const all = computed(() => [...props.repository.waiting, ...rest.value.flatMap((r) => r.changes)]);
const shown = computed(() => all.value.slice(0, asMany.value));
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
  <AboveCommits :page="page" :production="production" :repository="repository" @changed="$emit('changed')" @errors-changed="$emit('errorsChanged')" />
  <ShippingSection v-if="shown.length" title="Commits" :bare="!above">
    <ChangeRows :changes="shown" :folder="repository.folder" :hue-of="hueOf" />
  </ShippingSection>
  <button v-if="shown.length && left > 0" type="button" class="btn quiet at-edge unreleased__more" :title="`${plural(left, 'commit')} left`" :disabled="loading.busy()" @click="showMore">More</button>
</template>

<style scoped>
.unreleased__more {
  margin-top: 8px;
}
</style>
