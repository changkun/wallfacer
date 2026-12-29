<script setup lang="ts">
// The one button of a form in which a person writes: under it, or in its field at the foot of a
// phone.
import { useIsAtFoot } from './foot';
import { hint } from './shortcuts';

defineProps<{ /** Why it cannot be sent yet, or ''. */ problem?: string; /** Nothing has to be sent, or it is on its way. */ disabled?: boolean }>();
const atFoot = useIsAtFoot();
</script>

<template>
  <!-- A press leaves the keyboard of a phone where it is. -->
  <button type="button" class="btn" :class="{ 'send-button': atFoot }" :disabled="!!problem || disabled" :title="problem || hint('submit')" @mousedown.prevent><slot /></button>
</template>

<style scoped>
/* It lies in the corner of the field, and has its curve. */
.send-button {
  border-radius: calc(var(--r-float) - 4px);
}
</style>
