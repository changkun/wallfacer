<script setup lang="ts">
// Whether each paragraph of a prompt becomes a task of its own.
import AppSwitch from '../ui/AppSwitch.vue';

const split = defineModel<boolean>({ required: true });
defineProps<{ /** How many tasks those would be. */ into: number }>();
</script>

<template>
  <div class="option" title="One per paragraph">
    <span class="option__name" aria-hidden="true">Split</span>
    <span class="option__value" aria-hidden="true">{{ tn(into, '{0} task', '{0} tasks') }}</span>
    <AppSwitch :on="split" :label="tn(into, 'Split into {0} task', 'Split into {0} tasks')" hide-label @change="split = $event" />
  </div>
</template>
