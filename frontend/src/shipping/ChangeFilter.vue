<script setup lang="ts">
// Which changes a list has, by what their records say.
import type { RecordOnly } from '../api/types.gen';
import AppSelect from '../ui/AppSelect.vue';
import { ONLY } from './record';

const only = defineModel<RecordOnly | ''>({ required: true });
</script>

<template>
  <AppSelect v-model="only" inline icon="filter" :usual="!only" aria-label="Commits" title="Filter" :options="ONLY" />
</template>
