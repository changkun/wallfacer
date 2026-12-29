<script setup lang="ts">
// Which specs the list shows by their status, beside the search over them.
import { choicesIn } from '../lib/display';
import AppSelect from '../ui/AppSelect.vue';
import { usePlanDisplay } from './display';
import { STATUSES } from './view';

const { view, change } = usePlanDisplay();
</script>

<template>
  <AppSelect :model-value="view.status" :options="choicesIn(STATUSES)" aria-label="Status" title="Status" small @update:model-value="change({ status: $event })" />
</template>
