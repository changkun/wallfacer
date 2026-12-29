<script setup lang="ts">
// Whether each paragraph of a prompt becomes a task of its own.
import { plural } from '../lib/format';
import AppSwitch from '../ui/AppSwitch.vue';

const split = defineModel<boolean>({ required: true });
defineProps<{ /** How many tasks those would be. */ into: number }>();
</script>

<template>
  <div class="option" title="One per paragraph">
    <span class="option__name" aria-hidden="true">Split</span>
    <span class="option__value" aria-hidden="true">{{ plural(into, 'task') }}</span>
    <AppSwitch :on="split" :label="`Split into ${plural(into, 'task')}`" hide-label @change="split = $event" />
  </div>
</template>
