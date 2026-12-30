<script setup lang="ts">
// The button of a new task. It is called after what it does: the task is added, or an agent
// starts with it.
import SubmitButton from '../ui/SubmitButton.vue';

defineProps<{ /** Whether an agent begins with it at once. */ starts?: boolean; /** Why it cannot be sent yet, or ''. */ problem: string; busy: boolean }>();
</script>

<template>
  <SubmitButton :problem="problem" :disabled="busy">{{ starts ? t('Start') : t('Add') }}</SubmitButton>
</template>
