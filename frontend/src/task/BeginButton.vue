<script setup lang="ts">
// The one button of a new task, under its form or in its field at the foot of a phone. It is
// called after what it does: the task is added, or an agent starts with it.
import { computed } from 'vue';
import { useIsAtFoot } from '../ui/foot';
import { hint } from '../ui/shortcuts';

const props = defineProps<{ /** Whether an agent begins with it at once. */ starts?: boolean; /** It becomes a routine. */ routine?: boolean; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
const atFoot = useIsAtFoot();
/** The menu of that field is called “Add” already. */
const name = computed(() => (atFoot.value && !props.starts ? (props.routine ? 'Add routine' : 'Add task') : undefined));
</script>

<template>
  <!-- A press leaves the keyboard of a phone where it is. -->
  <button type="button" class="btn" :class="{ 'send-button': atFoot }" :aria-label="name" :disabled="!!problem || busy" :title="problem || hint('submit')" @mousedown.prevent>{{ starts ? 'Start' : 'Add' }}</button>
</template>

<style scoped>
/* It lies in the corner of the field, and has its curve. */
.send-button {
  border-radius: calc(var(--r-float) - 4px);
}
</style>
