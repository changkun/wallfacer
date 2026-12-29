<script setup lang="ts">
// The buttons under the form of a new task: it is added, or added and started. What cannot
// begin now, or not on this computer, is only added.
import { hint } from '../ui/shortcuts';
import type { Beginnings } from './taskForm';

defineProps<{ names: Beginnings; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const emit = defineEmits<{ add: [start: boolean] }>();
</script>

<template>
  <button v-if="names.start" type="button" class="btn ghost" :disabled="!!problem || busy" :title="problem" @click="emit('add', true)">{{ names.start }}</button>
  <button type="button" class="btn" :disabled="!!problem || busy" :title="problem || hint('submit')" @click="emit('add', false)">{{ names.add }}</button>
</template>
