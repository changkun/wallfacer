<script setup lang="ts">
// The button of a new task. It is called after what it does: the task is added, or an agent
// starts with it.
import { computed } from 'vue';
import { useIsAtFoot } from '../ui/foot';
import SubmitButton from '../ui/SubmitButton.vue';

const props = defineProps<{ /** Whether an agent begins with it at once. */ starts?: boolean; /** It becomes a routine. */ routine?: boolean; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const atFoot = useIsAtFoot();
/** The menu of that field is called “Add” already. */
const name = computed(() => (atFoot.value && !props.starts ? (props.routine ? 'Add routine' : 'Add task') : undefined));
</script>

<template>
  <SubmitButton :aria-label="name" :problem="problem" :disabled="busy">{{ starts ? 'Start' : 'Add' }}</SubmitButton>
</template>
