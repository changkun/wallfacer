<script setup lang="ts">
// The buttons under the form of a new task: Start, and beside it the way to only add it. What
// cannot begin now, or not on this computer, is only added.
import { hint } from '../ui/shortcuts';
import type { Beginnings } from './taskForm';

defineProps<{ names: Beginnings; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const emit = defineEmits<{ add: [start: boolean] }>();
</script>

<template>
  <button v-if="names.start" type="button" class="btn ghost" :disabled="!!problem || busy" :title="problem" @click="emit('add', false)">{{ names.add }}</button>
  <button type="button" class="btn" :disabled="!!problem || busy" :title="problem || hint('submit')" @click="emit('add', !!names.start)">{{ names.start || names.add }}</button>
</template>
