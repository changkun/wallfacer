<script setup lang="ts">
// A way to merge and release that the repositories or the organization suggest, as one row:
// it is taken or put aside. What else can be done with it is the slot.
import AppIcon from '../ui/AppIcon.vue';
import { found, wayOf, type Offer } from './choices';

defineProps<{ offer: Offer; /** The newest version, where it is known. */ tag?: string; busy: boolean; /** Nothing else on the page comes before it. */ first?: boolean }>();
defineEmits<{ take: []; aside: [] }>();
</script>

<template>
  <div class="row suggested" role="group" aria-label="Suggestion">
    <div class="row-main">
      <span class="row-title" :title="wayOf(offer)">{{ wayOf(offer) }}</span>
      <span class="row-help" :title="found(offer, tag)">{{ found(offer, tag) }}</span>
    </div>
    <div class="row-end">
      <button type="button" class="btn" :class="first ? 'sm' : 'quiet lead'" :disabled="busy" @click="$emit('take')">Use</button>
      <slot />
      <button type="button" class="icon-btn" aria-label="Dismiss" title="Dismiss" @click="$emit('aside')"><AppIcon name="close" :size="14" /></button>
    </div>
  </div>
</template>

<style scoped>
.suggested .row-help,
.suggested .row-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggested .row-main {
  gap: 0;
}
.suggested {
  gap: 10px;
}
/* On a phone the words have the line, and what can be done stands below them. */
@media (max-width: 600px) {
  .suggested {
    flex-wrap: wrap;
  }
  .suggested .row-main {
    flex-basis: 100%;
  }
}
</style>
