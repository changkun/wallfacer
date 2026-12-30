<script setup lang="ts">
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import SideFilter from './SideFilter.vue';
import type { SideTools } from './sideTools';

defineProps<{ of: SideTools; /** Nothing new can begin here. */ closed?: boolean }>();
</script>

<template>
  <SideFilter v-if="of.filters.value" :of="of" />
  <AppMenu v-if="of.more.value.length && !of.filters.value" :items="of.more.value" label="Plan actions" @select="of.go" />
  <button v-if="!of.filters.value" type="button" class="icon-btn" aria-label="Filter" title="Filter" @click="of.filter(true)"><AppIcon name="filter" /></button>
  <button v-if="of.add.value && !closed" type="button" class="icon-btn" :aria-label="of.add.value.label" :title="of.add.value.label" @click="of.add.value.run()"><AppIcon name="add" :size="18" /></button>
</template>
