<script setup lang="ts">
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import type { SideTools } from './sideTools';

defineProps<{ of: SideTools; /** Nothing new can begin here. */ closed?: boolean }>();
</script>

<template>
  <AppMenu v-if="of.more.value.length" :items="of.more.value" label="Plan actions" @select="of.go" />
  <button type="button" class="icon-btn" :class="{ on: of.filters.value }" aria-label="Filter" title="Filter" :aria-pressed="of.filters.value" @click="of.filter()"><AppIcon name="filter" /></button>
  <button v-if="of.add.value && !closed" type="button" class="icon-btn" :aria-label="of.add.value.label" :title="of.add.value.label" @click="of.add.value.run()"><AppIcon name="add" :size="18" /></button>
</template>
