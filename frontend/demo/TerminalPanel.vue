<script setup lang="ts">
// Stands in the place of the terminal, which needs a shell.
import { computed } from 'vue';
import { useDockStore } from '../src/terminal/dock';
import NeedsProgram from './NeedsProgram.vue';

const props = defineProps<{ target: HTMLElement | null; here: boolean }>();
const dock = useDockStore();
const open = computed(() => props.here && dock.isOpen('terminal'));
</script>

<template>
  <Teleport :to="target" :disabled="!target">
    <section v-show="open" class="no-terminal" aria-label="Terminal">
      <button type="button" class="btn quiet no-terminal__close" @click="dock.closeTerminal()">Close</button>
      <NeedsProgram line="The demo has no terminal. Install Wallfacer to use it." guide="/docs/guide/getting-started" />
    </section>
  </Teleport>
</template>

<style scoped>
.no-terminal {
  position: relative;
  display: grid;
  width: 100%;
  height: 100%;
  overflow: auto;
  background: var(--bg);
}
.no-terminal__close {
  position: absolute;
  top: 8px;
  right: 8px;
}
</style>
