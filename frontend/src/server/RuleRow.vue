<script setup lang="ts">
// One rule: what it is about, its value in the slot, and whether a person who has a reason
// can do it anyway. That is asked only once the rule says something.
import { t } from '../i18n';
import AppSelect from '../ui/AppSelect.vue';

defineProps<{ title: string; help?: string; /** Whether somebody can do it anyway. Absent when that is not to be asked. */ exceptions?: 'ask' | 'firm' }>();
const emit = defineEmits<{ firm: [boolean] }>();

const EXCEPTIONS = [{ value: 'ask', label: t('Exceptions') }, { value: 'firm', label: t('No exceptions') }];
</script>

<template>
  <div class="row rule">
    <span class="row-main">
      <span class="row-title">{{ title }}</span>
      <span v-if="help" class="row-help">{{ help }}</span>
    </span>
    <span class="row-end">
      <AppSelect
        v-if="exceptions" small :model-value="exceptions" :options="EXCEPTIONS" :aria-label="t('{0}: exceptions', title)"
        :title="exceptions === 'ask' ? t('A reason is required') : undefined" @update:model-value="emit('firm', $event === 'firm')"
      />
      <slot />
    </span>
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
.group .rule > .row-main {
  padding-top: calc((var(--h-control) - 1lh) / 2);
}
</style>
