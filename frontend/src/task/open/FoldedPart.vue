<script setup lang="ts">
// A part of the open task that is one line until somebody wants it, like the lines of the checks.
import AppIcon from '../../ui/AppIcon.vue';

defineProps<{ title: string }>();
</script>

<template>
  <details class="folded part">
    <summary><AppIcon class="part__opens" name="chevron-right" :size="12" /> {{ title }}</summary>
    <div class="part__in"><slot /></div>
  </details>
</template>

<style scoped>
.part > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(36px, var(--touch));
  margin-inline: -6px;
  padding: 0 6px;
  border-radius: var(--r-sm);
  list-style: none;
  cursor: pointer;
}
.part > summary::-webkit-details-marker {
  display: none;
}
.part > summary:hover {
  background: var(--bg-hover);
}
.part__opens {
  color: var(--ink-4);
}
.part[open] > summary > .part__opens {
  rotate: 90deg;
}
.part__in {
  padding: 4px 0 18px 20px;
}
/* On a phone the arrow follows the word, as in the lines of the checks. */
@media (max-width: 860px) {
  .part > summary {
    gap: 4px;
  }
  .part__opens {
    order: 1;
  }
  .part__in {
    padding-left: 0;
  }
}
</style>
