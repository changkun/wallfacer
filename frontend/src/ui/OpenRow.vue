<script setup lang="ts">
// A row of a group with more behind it: what it is and how it stands in one line, and the rest
// of it below once it is pressed, where its name begins.
import { ref, watch } from 'vue';
import AppIcon from './AppIcon.vue';

defineProps<{ name: string; /** Which one it is, in grey behind the name. */ note?: string }>();
const open = defineModel<boolean>('open', { default: false });
/** The rest is hidden when the row is closed again and not taken away, with what is typed in it. */
const wasOpen = ref(false);
watch(open, (now) => { if (now) wasOpen.value = true; }, { immediate: true });
</script>

<template>
  <section class="open-row" :aria-label="name">
    <div class="row clickable open-row__head">
      <slot name="icon" />
      <button type="button" class="row-title open-row__name" :aria-expanded="open" @click="open = !open">{{ name }}</button>
      <span class="row-help open-row__note" :title="note">{{ note }}</span>
      <slot name="state" />
      <AppIcon class="open-row__mark" :name="open ? 'chevron-down' : 'chevron-right'" :size="14" />
    </div>
    <div v-if="wasOpen" v-show="open" class="rows open-row__more" :class="{ 'open-row__more--marked': $slots.icon }"><slot /></div>
  </section>
</template>

<style scoped>
.open-row__head {
  position: relative;
}
.open-row__name {
  flex: none;
  max-width: 60%;
}
/* The button covers the row, so it is pressed anywhere. */
.open-row__name::after {
  content: '';
  position: absolute;
  inset: 0;
}
.open-row__name:focus-visible {
  outline: none;
}
.open-row__head:has(.open-row__name:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.open-row__note.row-help {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.open-row__mark {
  flex: none;
  color: var(--ink-3);
}
.open-row__more {
  padding-block: 6px 12px;
}
/* The mark of 18px and the space after it. */
.open-row__more--marked {
  padding-left: calc(18px + var(--gap-inline));
}
</style>
