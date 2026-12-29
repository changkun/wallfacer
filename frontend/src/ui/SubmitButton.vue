<script setup lang="ts">
// The one button of a form in which a person writes. It is in the field itself.
import { hint } from './shortcuts';

defineProps<{ /** Why it cannot be sent yet, or ''. */ problem?: string; /** Nothing has to be sent, or it is on its way. */ disabled?: boolean }>();
</script>

<template>
  <!-- A press leaves the keyboard of a phone where it is. -->
  <button type="button" class="btn" :disabled="!!problem || disabled" :title="problem || hint('submit')" @mousedown.prevent><slot /></button>
</template>
