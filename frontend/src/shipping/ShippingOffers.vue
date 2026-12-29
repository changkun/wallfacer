<script setup lang="ts">
// Other ways to merge and release than the one that is chosen, as the repositories of the open
// workspace or its organization suggest them.
import { onMounted } from 'vue';
import { useOffersStore } from './offers';
import SuggestedShipping from './SuggestedShipping.vue';

const offers = useOffersStore();
onMounted(() => { if (offers.known) void offers.reload(); });
</script>

<template>
  <SuggestedShipping
    v-for="offer in offers.offers" :key="JSON.stringify([offer.names, offer.shipping, offer.check])" :offer="offer"
    :busy="offers.busy()" @take="offers.take(offer)" @aside="offers.putAside(offer)"
  />
</template>
