<script setup lang="ts">
// The product in the place of the workspace, while there is none. It leads to the first page.
import { RouterLink } from 'vue-router';
import { PRODUCT } from '../lib/product';
import BrandMark from '../ui/BrandMark.vue';

defineProps<{ /** Only the mark. */ folded?: boolean }>();
</script>

<template>
  <RouterLink to="/" class="brand-home" :class="{ 'brand-home--fold': folded }" :aria-label="PRODUCT" :title="folded ? PRODUCT : undefined">
    <BrandMark :size="18" in-link />
    <span v-if="!folded">{{ PRODUCT }}</span>
  </RouterLink>
</template>

<style scoped>
.brand-home {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-height: var(--h-control);
  padding: 0 var(--row-reach);
  border-radius: var(--r-sm);
  color: var(--ink);
  font-weight: var(--fw-medium);
  text-decoration: none;
}
.brand-home--fold {
  padding: 0;
}
</style>
