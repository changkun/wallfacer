<script setup lang="ts">
// The page of one agent or one workflow: its name with what can be done with it, its parts in a
// column that is good to read, and its runs, beside them where there is room. What is changed is
// saved from here, and what is saved can be tried.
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
  <PageFrame :title="title" :description="description" width="full" actions-in-bar>
    <template v-if="$slots.name" #name><slot name="name" /></template>
    <!-- Save comes at the left of the others, so they stay where they are. -->
    <template #actions>
      <button v-if="unsaved" type="button" class="btn sm" :disabled="saving" @click="emit('save')">{{ saving ? 'Saving…' : 'Save' }}</button>
      <button v-if="workflow" type="button" class="btn quiet lead" :disabled="changed" :title="changed ? 'Save your changes first' : undefined" @click="trying = true">Try</button>
      <slot name="actions" />
    </template>

    <p v-if="error" class="definition__error" role="alert">{{ error }}</p>
    <slot name="picture" />
    <div class="definition">
      <div class="definition__parts"><slot /></div>
      <slot name="runs" />
    </div>
    <TryDialog v-if="trying" :workflow="workflow" :name="title" @close="trying = false" @started="started" />
  </PageFrame>
</template>

<style scoped>
.definition {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 28px 40px;
}
.definition__parts {
  flex: 1 1 520px;
  min-width: min(100%, 300px);
  max-width: 680px;
}
/* The runs, which stand below the parts where the two do not fit beside each other. */
.definition__parts + :deep(section) {
  flex: 1 1 300px;
  min-width: 0;
  max-width: 680px;
  margin-top: 0;
}
.definition__error {
  margin: 0 0 14px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
</style>
