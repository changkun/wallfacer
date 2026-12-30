<script setup lang="ts">
// The page of one agent or one workflow: its name with what can be done with it, its parts, and
// its runs below them. What is changed is saved from here, and what is saved can be tried.
import { ref } from 'vue';
import PageFrame from '../ui/PageFrame.vue';
import TryDialog from './TryDialog.vue';

withDefaults(defineProps<{
  title: string;
  description?: string;
  /** The short name of the workflow that Try runs. Without one it cannot be tried. */
  workflow?: string;
  /** There is something to save. */
  unsaved?: boolean;
  /** It is not as it was saved. */
  changed?: boolean;
  saving?: boolean;
  /** Why it was not saved. */
  error?: string;
}>(), { description: '', workflow: '', error: '' });
const emit = defineEmits<{ save: []; started: [task: string] }>();

const trying = ref(false);
function started(task: string) {
  trying.value = false;
  emit('started', task);
}
</script>

<template>
  <PageFrame :title="title" :description="description" actions-in-bar>
    <template v-if="$slots.name" #name><slot name="name" /></template>
    <!-- Save comes at the left of the others, so they stay where they are. -->
    <template #actions>
      <button v-if="unsaved" type="button" class="btn sm" :disabled="saving" @click="emit('save')">{{ saving ? t('Saving…') : t('Save') }}</button>
      <button v-if="workflow" type="button" class="btn quiet lead" :disabled="changed" :title="changed ? t('Save your changes first') : undefined" @click="trying = true">Try</button>
      <slot name="actions" />
    </template>

    <p v-if="error" class="definition__error" role="alert">{{ error }}</p>
    <slot name="picture" />
    <slot />
    <slot name="runs" />
    <TryDialog v-if="trying" :workflow="workflow" :name="title" @close="trying = false" @started="started" />
  </PageFrame>
</template>

<style scoped>
.definition__error {
  margin: 0 0 14px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
</style>
