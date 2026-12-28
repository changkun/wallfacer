<script setup lang="ts">
// One line of the page about something that needs nobody. A press shows what is behind it.
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ title: string; about: string }>();
const open = defineModel<boolean>({ default: false });
</script>

<template>
  <section class="ship-fold" :aria-label="title">
    <button type="button" class="ship-fold__line" :aria-expanded="open" @click="open = !open">
      <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="13" />
      <span class="ship-fold__title">{{ title }}</span>
      <span class="ship-fold__about">{{ about }}</span>
    </button>
    <div v-if="open" class="ship-fold__body"><slot /></div>
  </section>
</template>

<style scoped>
.ship-fold {
  border-top: 1px solid var(--rule);
}
.ship-fold__line {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 38px;
  padding: 0 10px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
  transition: background-color var(--dur-hover);
}
.ship-fold__line:hover {
  background: var(--bg-hover);
}
.ship-fold__line > svg {
  flex: none;
  color: var(--ink-3);
}
.ship-fold__title {
  flex: none;
  font-weight: var(--fw-medium);
}
.ship-fold__about {
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-fold__body {
  padding: 2px 0 16px 21px;
}
@media (max-width: 720px) {
  .ship-fold__body {
    padding-left: 0;
  }
}
</style>
