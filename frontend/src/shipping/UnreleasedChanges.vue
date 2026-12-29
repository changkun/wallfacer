<script setup lang="ts">
// What of a repository would go out with the next release, the newest first, with the button
// that makes it. Where nobody has chosen how it is released, the way to begin is here too.
import { computed, ref, watch } from 'vue';
import type { RecordOnly } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { answerOf, releases, whyNot } from './answer';
import ChangeFilter from './ChangeFilter.vue';
import ChangeList from './ChangeList.vue';
import type { Patch } from './choices';
import type { Repository } from './facts';
import { useOffersStore } from './offers';
import ReleaseButton from './ReleaseButton.vue';
import ShippingSection from './ShippingSection.vue';
import ShipSetup from './ShipSetup.vue';

const props = defineProps<{ repository: Repository; /** Nothing on the page waits for the person. */ first: boolean }>();
defineEmits<{ release: [] }>();

const answer = computed(() => answerOf(props.repository));
const why = computed(() => whyNot(props.repository));
const known = computed(() => ({ changes: props.repository.waiting, next: props.repository.waiting_next }));
const only = ref<RecordOnly | ''>('');

// Until a repository makes releases, it has what was found in it, and the way to begin.
const open = useOpenWorkspaceStore();
const offers = useOffersStore();
const draft = ref<Patch | null>(null);
watch(() => props.repository.folder, () => { only.value = ''; draft.value = null; });
const isUnset = computed(() => {
  const { by_tag, folder } = props.repository;
  return !by_tag && (open.state?.workspace.shipping_of[folder] ?? open.state?.workspace.shipping)?.release === 'none';
});
const offer = computed(() => offers.offers.find((o) => (!o.names.length || o.names.includes(props.repository.name))
  && (offers.undecided || (o.shipping.release === 'tag' && isUnset.value))));
const canBegin = computed(() => (releases(props.repository) || offers.undecided) && isUnset.value && !offer.value && !draft.value);
function begin() {
  const { folder } = props.repository;
  const { shipping, shipping_of, folders } = open.state!.workspace;
  const own = shipping_of[folder];
  draft.value = own || folders.length > 1 ? { shipping_of: { ...shipping_of, [folder]: own ?? shipping } } : { shipping };
}
const isEmpty = computed(() => !props.repository.waiting.length && !releases(props.repository) && !offer.value && !draft.value && !canBegin.value);
</script>

<template>
  <ShippingSection v-if="!isEmpty" :title="answer.text" label="Commits" :hint="answer.hint">
    <template v-if="repository.waiting.some((c) => c.entries.length)" #beside><ChangeFilter v-model="only" /></template>
    <template v-if="canBegin || (repository.by_tag && repository.waiting.length)" #tool>
      <button v-if="canBegin" type="button" class="btn quiet lead" @click="begin">Set up…</button>
      <ReleaseButton v-else :repository="repository" @release="$emit('release')" />
    </template>
    <template #list>
      <p v-if="why" class="unreleased__why">{{ why }}</p>
      <ShipSetup v-model:draft="draft" :repository="repository" :offer="offer" :first="first && !repository.by_tag" />
      <ChangeList v-if="repository.waiting.length" :folder="repository.folder" :url="repository.url" :only="only" :known="known" />
    </template>
  </ShippingSection>
</template>

<style scoped>
.unreleased__why {
  margin: 0 0 6px;
  color: var(--ink-3);
}
</style>
