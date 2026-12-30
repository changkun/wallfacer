<script setup lang="ts">
// How a repository is merged and released, on the page about it while nobody has chosen that:
// what was found in it as one row, and in its place the rows to choose from once the person
// changes it or begins without a suggestion.
import { computed } from 'vue';
import type { Shipping } from '../api/types.gen';
import { t } from '../i18n';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { changeOf, type Offer, type Patch } from './choices';
import type { Repository } from './facts';
import { useOffersStore } from './offers';
import ShipSettings from './ShipSettings.vue';
import SuggestedShipping from './SuggestedShipping.vue';

const props = defineProps<{ repository: Repository; offer?: Offer; /** Nothing on the page comes before the suggestion. */ first: boolean }>();
/** What is not saved yet. */
const draft = defineModel<Patch | null>('draft', { required: true });

const offers = useOffersStore();
const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const written = computed(() => draft.value && ('shipping' in draft.value ? draft.value.shipping : draft.value.shipping_of[props.repository.folder]));
function change(shipping: Shipping) {
  const is = draft.value!;
  draft.value = 'shipping' in is ? { ...is, shipping } : { ...is, shipping_of: { ...is.shipping_of, [props.repository.folder]: shipping } };
}
const saving = useAction(async () => {
  await workspaces.update(open.id, changeOf(draft.value!, open.state!.workspace));
  draft.value = null;
}, { failed: t('The change was not saved.') });
</script>

<template>
  <section v-if="written" class="ship-setup" aria-label="Setup">
    <ShipSettings :shipping="written" :check="draft!.check" :of="repository.name" @change="change" @check="draft = { ...draft!, check: $event }" />
    <div class="ship-setup__foot">
      <button type="button" class="btn quiet" @click="draft = null">Cancel</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">Save</button>
    </div>
  </section>
  <SuggestedShipping v-else-if="offer" class="ship-setup" :offer="offer" :tag="repository.releases[0]?.tag" :busy="offers.busy()" :first="first" @take="offers.take(offer)" @aside="offers.putAside(offer)">
    <button type="button" class="btn quiet" @click="draft = offer.patch">Change</button>
  </SuggestedShipping>
</template>

<style scoped>
/* On the page and not in a card: its words stand at the edge of what is around it, and no line
   parts it from the changes below. */
.ship-setup {
  margin: 0 -14px 6px;
}
.ship-setup.row,
.ship-setup :deep(.row) {
  border-top: 0;
}
.ship-setup__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  padding: 6px 14px;
}
</style>
