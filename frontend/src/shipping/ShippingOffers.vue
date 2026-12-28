<script setup lang="ts">
// How the repositories of the open workspace say that they ship, where that is not
// what is chosen. It changes nothing until the person takes it, and one that they
// put aside in this browser is not shown there again. Where nobody has chosen yet, the
// Shipping page asks.
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { ShippingProposals } from '../api/types.gen';
import { steady } from '../lib/steady';
import { getStored, setStored } from '../lib/storage';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { forAll, found, offersOf, sentence, type Offer } from './choices';
import FirstChoice from './FirstChoice.vue';

const props = defineProps<{ /** It asks for a choice when there is none. */ asks?: boolean }>();
const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const chosen = computed(() => JSON.stringify([open.state?.workspace.shipping, open.state?.workspace.shipping_of]));

// A failure is not shown: a proposal is a help, and nothing is missing without it.
const proposals = useResource(async (signal) => {
  if (!open.folders.length) return { proposals: [] };
  return api<ShippingProposals>('GET', inWorkspace('/shipping/proposals'), undefined, signal);
}, { reloadOn: [chosen, () => open.foldersKey], forgetOn: [() => open.id] });

const key = computed(() => `wallfacer-shipping-aside:${open.id}`);
const aside = ref<string[]>([]);
watch(key, () => { aside.value = JSON.parse(getStored(key.value) ?? '[]') as string[]; }, { immediate: true });
const nameOf = (offer: Offer) => `${offer.names.join()}: ${sentence(offer.shipping)}`;
const offers = computed(() => {
  const workspace = open.state?.workspace;
  return workspace ? offersOf(proposals.data.value?.proposals ?? [], workspace) : [];
});
/**
 * What to ask first: what fits all repositories, or else what holds now. It begins a sentence that the person
 * changes, which a new state of the workspace does not undo.
 */
const first = steady(() => {
  if (!props.asks || !proposals.data.value?.undecided) return undefined;
  return offers.value.find((o) => !o.names.length) ?? forAll([], open.state!.workspace.shipping);
});
const shown = (offer: Offer) => !aside.value.includes(nameOf(offer));
const others = computed(() => offers.value.filter((o) => o !== first.value && shown(o)));
function putAside(offer: Offer) {
  aside.value = [...aside.value, nameOf(offer)];
  setStored(key.value, JSON.stringify(aside.value));
}

const taking = useAction((offer: Offer) => workspaces.update(open.id, offer.patch), { failed: 'The change was not saved.' });
</script>

<template>
  <FirstChoice v-if="first && shown(first)" :offer="first" :busy="taking.busy()" @take="taking.run({ ...first, patch: { shipping: $event } })" @aside="putAside(first)" />
  <section v-for="offer in others" :key="nameOf(offer)" class="offer" aria-label="Proposal">
    <div class="offer__text">
      <p class="offer__found">{{ offer.names.length ? `${offer.names.join()}: ` : '' }}{{ found(offer.reasons) }}</p>
      <p>{{ sentence(offer.shipping) }}</p>
    </div>
    <div class="offer__actions">
      <button type="button" class="btn quiet" @click="putAside(offer)">Not now</button>
      <button type="button" class="btn quiet lead" :disabled="taking.busy()" @click="taking.run(offer)">Ship like this</button>
    </div>
  </section>
</template>

<style scoped>
.offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 12px;
  padding: 9px 10px 9px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  font-size: var(--fs-base);
}
.offer__text {
  flex: 1 1 260px;
  min-width: 0;
}
.offer p {
  margin: 0;
  line-height: 1.5;
}
.offer__found {
  color: var(--ink-3);
}
/* They stay together, and at the end of the line below the text on a phone. */
.offer__actions {
  display: flex;
  gap: 6px;
  margin-left: auto;
}
</style>
