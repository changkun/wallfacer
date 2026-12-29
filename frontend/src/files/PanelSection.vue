<script setup lang="ts">
// A list below the files of the workspace, closed until the person opens it, so that the files
// keep the height.
import { ref, watch } from 'vue';
import { count } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{ title: string; count: number; /** Under which name the browser keeps whether it is open. */ kept: string }>();
const open = ref(getStored(props.kept) === '1');
watch(open, (on) => setStored(props.kept, on ? '1' : '0'));
</script>

<template>
  <section class="panel-section" :aria-label="title">
    <button type="button" class="panel-section__head" :aria-expanded="open" @click="open = !open">
      <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="12" />
      {{ title }}
      <span class="count">{{ count(props.count) }}</span>
    </button>
    <div v-if="open" class="panel-section__body"><slot /></div>
  </section>
</template>

<style scoped>
.panel-section {
  flex: none;
  display: flex;
  flex-direction: column;
  max-height: 45%;
  border-top: 1px solid var(--rule);
}
.panel-section__head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  height: max(34px, var(--touch));
  padding: 0 14px 0 12px;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  cursor: pointer;
}
.panel-section__head > svg {
  color: var(--ink-3);
}
.panel-section__head:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.panel-section__head > .count {
  margin-left: auto;
}
.panel-section__body {
  overflow-y: auto;
  padding: 0 6px 8px;
}
</style>
