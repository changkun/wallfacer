<script setup lang="ts">
// The label whose issues become tasks, saved when the person has changed it. Without
// a label none do, so an empty field switches it off.
import { onMounted, ref, watch } from 'vue';

const props = defineProps<{ label: string; busy: boolean; error: string; /** The person has just asked for it. */ asked: boolean }>();
const emit = defineEmits<{ save: [string] }>();

const typed = ref(props.label);
const field = ref<HTMLInputElement | null>(null);
watch(() => props.label, (label) => { typed.value = label; });
onMounted(() => { if (props.asked) field.value?.focus(); });

function save() {
  const label = typed.value.trim();
  if (label !== props.label) emit('save', label);
}
</script>

<template>
  <label class="issue-label">
    <span>Label</span>
    <input
      ref="field" v-model="typed" class="field" type="text" autocomplete="off" autocapitalize="off" spellcheck="false"
      :readonly="busy" :aria-invalid="!!error" @change="save"
    >
  </label>
  <span v-if="error" class="row-help issue-label__wrong" role="alert">{{ error }}</span>
</template>

<style scoped>
.issue-label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.issue-label .field {
  flex: 1;
  min-width: 0;
  max-width: 220px;
}
.issue-label .field[aria-invalid='true'] {
  border-color: var(--err);
}
.issue-label__wrong {
  color: var(--err-ink);
}
</style>
