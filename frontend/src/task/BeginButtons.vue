<script setup lang="ts">
// The buttons of a new task, under its form or in its field at the foot of a phone: it is added, or added and started. What cannot
// begin now, or not on this computer, is only added.
import { useIsAtFoot } from '../ui/foot';
import SendButton from '../ui/SendButton.vue';
import { hint } from '../ui/shortcuts';
import type { Beginnings } from './taskForm';

defineProps<{ names: Beginnings; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const emit = defineEmits<{ add: [start: boolean] }>();
const atFoot = useIsAtFoot();
</script>

<template>
  <button v-if="names.start" type="button" class="btn ghost" :disabled="!!problem || busy" :title="problem" @click="emit('add', true)">{{ names.start }}</button>
  <SendButton v-if="atFoot" :label="names.add" :busy="busy" :disabled="!!problem" :title="problem" @click="emit('add', false)" />
  <button v-else type="button" class="btn" :disabled="!!problem || busy" :title="problem || hint('submit')" @click="emit('add', false)">{{ names.add }}</button>
</template>
