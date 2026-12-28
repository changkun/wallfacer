<script setup lang="ts">
// Asks once how the work of the workspace ships, as a sentence that the person can change
// before they take it.
import { ref, watch } from 'vue';
import type { Shipping } from '../api/types.gen';
import { found, type Offer } from './choices';
import ShippingSentence from './ShippingSentence.vue';

const props = defineProps<{ offer: Offer; busy: boolean }>();
defineEmits<{ take: [Shipping]; aside: [] }>();
const shipping = ref(props.offer.shipping);
watch(() => props.offer.shipping, (now) => { shipping.value = now; });
</script>

<template>
  <section class="card first-choice" aria-labelledby="first-choice">
    <h2 id="first-choice">How does your work reach the people who use it?</h2>
    <p v-if="offer.reasons.length">{{ found(offer.reasons) }}</p>
    <ShippingSentence :shipping="shipping" of="the workspace" @change="shipping = $event" />
    <div class="first-choice__actions">
      <button type="button" class="btn quiet" @click="$emit('aside')">Not now</button>
      <button type="button" class="btn sm" :disabled="busy" @click="$emit('take', shipping)">Ship like this</button>
    </div>
  </section>
</template>

<style scoped>
.first-choice {
  margin-bottom: 20px;
  padding: 14px 16px;
}
h2 {
  margin: 0 0 6px;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
p {
  margin: 0 0 4px;
  color: var(--ink-3);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.first-choice__actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  margin-top: 8px;
}
</style>
