<script setup lang="ts">
// The buttons of a new task, under its form or in its field at the foot of a phone: it is added, or added and started. What cannot
// begin now, or not on this computer, is only added.
import { useIsAtFoot } from '../ui/foot';
import SendButton from '../ui/SendButton.vue';
import { hint } from '../ui/shortcuts';

defineProps<{ /** Whether it can be started at once. */ starts: boolean; /** It becomes a routine. */ routine?: boolean; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const emit = defineEmits<{ add: [start: boolean] }>();
const atFoot = useIsAtFoot();
</script>

<template>
  <button v-if="starts" type="button" class="btn ghost" :disabled="!!problem || busy" :title="problem" @click="emit('add', true)">Start</button>
  <!-- The menu of that field is called “Add” already. -->
  <SendButton v-if="atFoot" :label="routine ? 'Add routine' : 'Add task'" :busy="busy" :disabled="!!problem" :title="problem" @click="emit('add', false)" />
  <button v-else type="button" class="btn" :disabled="!!problem || busy" :title="problem || hint('submit')" @click="emit('add', false)">Add</button>
</template>
