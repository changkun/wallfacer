<script setup lang="ts">
// Other ways to a release than the one that is chosen, as the repositories of the open
// workspace or its organization suggest them.
import { onMounted } from 'vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { found, type Offer } from './choices';
import { useOffersStore } from './offers';
import ShipFlow from './ShipFlow.vue';

defineProps<{ /** The one that the page has above already. */ above?: Offer }>();
const offers = useOffersStore();
const workspace = useOpenWorkspaceStore();
onMounted(() => { if (offers.known) void offers.reload(); });
</script>

<template>
  <section v-for="offer in offers.offers.filter((o) => o !== above)" :key="JSON.stringify([offer.names, offer.shipping, offer.check])" class="card offer" aria-label="Suggestion">
    <p>{{ found(offer, undefined, workspace.folders.length > 1) }}</p>
    <div class="offer__actions">
      <button type="button" class="btn quiet" @click="offers.putAside(offer)">Not now</button>
      <button type="button" class="btn quiet lead" :disabled="offers.busy()" @click="offers.take(offer)">Use this</button>
    </div>
    <ShipFlow class="offer__flow" :shipping="offer.shipping" :check="offer.check" :of="offer.names.join() || 'the workspace'" fixed />
  </section>
</template>

<style scoped>
.offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 14px;
  padding: 12px 14px 14px;
}
.offer p {
  flex: 1 1 240px;
  margin: 0;
  font-size: var(--fs-base);
}
.offer__actions {
  display: flex;
  gap: 6px;
}
.offer__flow {
  flex: 1 1 100%;
}
</style>
