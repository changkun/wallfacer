<script setup lang="ts">
// A part of a page that is one line until somebody wants it: its name, an arrow and what is to be
// known of it before. The name is cut while it is one line, and whole above what it opens.
import { ref, watch } from 'vue';
import AppIcon from './AppIcon.vue';

defineProps<{ title: string }>();
defineSlots<{ default: () => unknown; /** Beside the name, in grey. */ beside?: () => unknown }>();
const open = defineModel<boolean>('open', { default: false });
/** What is in it is drawn once it is wanted, which can be the changes to many files, and stays from then on. */
const wanted = ref(false);
watch(open, (now) => { wanted.value ||= now; }, { immediate: true });
</script>

<template>
  <details class="folded" :open="open" @toggle="open = ($event.target as HTMLDetailsElement).open">
    <summary>
      <span class="folded__name" :title="title">{{ title }}</span>
      <AppIcon class="folded__opens" name="chevron-right" :size="12" />
      <!-- Without the space between them, two parts are read out as one word. -->
      <template v-if="$slots.beside">{{ ' ' }}<span class="folded__beside"><slot name="beside" /></span></template>
    </summary>
    <div v-if="wanted" class="folded__in"><slot /></div>
  </details>
</template>

<style scoped>
.folded > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 0 8px;
  border-radius: var(--r-sm);
  list-style: none;
  cursor: pointer;
}
.folded > summary::-webkit-details-marker {
  display: none;
}
.folded > summary:hover {
  background: var(--bg-hover);
}
.folded__name {
  min-width: 0;
}
.folded:not([open]) > summary > .folded__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.folded__opens {
  flex: none;
  color: var(--ink-4);
}
.folded[open] > summary > .folded__opens {
  rotate: 90deg;
}
.folded__beside {
  display: flex;
  flex: none;
  align-items: baseline;
  gap: 8px;
  margin-left: 4px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.folded__in {
  padding: 4px 0 18px;
}
</style>
