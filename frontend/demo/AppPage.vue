<script setup lang="ts">
// The page of the app of the example project, which no computer runs here.
import { computed } from 'vue';
import { pageOf } from './exampleApp';

const props = defineProps<{ address: string; framed: boolean; phone: boolean }>();
const page = computed(() => pageOf(props.address));
</script>

<template>
  <iframe class="app-page" :class="{ 'app-page--phone': phone }" :srcdoc="page" title="The app of the example" sandbox="allow-scripts" />
</template>

<style scoped>
.app-page {
  flex: 1 0 460px;
  align-self: center;
  width: 100%;
  min-height: 460px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: Canvas;
  color-scheme: light;
}
.app-page--phone {
  width: min(390px, 100%);
  flex-basis: 720px;
}
</style>
