<script setup lang="ts">
// One rule: what it is about, its value in the slot, and whether a person who has a reason
// can do it anyway. That is asked only once the rule says something.
import AppSelect from '../ui/AppSelect.vue';

defineProps<{ title: string; help?: string; /** Whether somebody can do it anyway. Absent when that is not to be asked. */ exceptions?: 'ask' | 'firm' }>();
const emit = defineEmits<{ firm: [boolean] }>();

const EXCEPTIONS = [{ value: 'ask', label: 'Exceptions allowed' }, { value: 'firm', label: 'No exceptions' }];
</script>

<template>
  <div class="row rule">
    <span class="row-main">
      <span class="row-title">{{ title }}</span>
      <span v-if="help" class="row-help">{{ help }}</span>
      <span v-if="exceptions" class="exceptions">
        <AppSelect small :model-value="exceptions" :options="EXCEPTIONS" :aria-label="`${title}: exceptions`" :title="exceptions === 'ask' ? 'A reason is required' : undefined" @update:model-value="emit('firm', $event === 'firm')" />
      </span>
    </span>
    <span class="row-end"><slot /></span>
  </div>
</template>

<style scoped>
/* The value stands in the line of the name, whatever is said below that. */
.rule {
  align-items: flex-start;
}
.rule > .row-end {
  min-height: var(--h-control);
}
/* Its words begin where those over it do. */
.exceptions {
  margin-left: -9px;
}
</style>
