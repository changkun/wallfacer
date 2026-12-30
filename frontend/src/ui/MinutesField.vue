<script setup lang="ts">
// Chooses a length of time in minutes: one of the usual ones from a list, or
// any other, typed.
import { computed, nextTick, ref } from 'vue';
import { minutes } from '../lib/format';
import AppSelect from './AppSelect.vue';
import { t } from '../i18n';

const props = withDefaults(defineProps<{
  /** Null while nothing is chosen. */
  modelValue: number | null;
  presets: { value: number; label: string }[];
  label: string;
  /** What a value that is not among the presets reads as. */
  describe?: (n: number) => string;
  block?: boolean;
}>(), { describe: minutes });
const emit = defineEmits<{
  /** Follows every key, as a form needs it. */
  'update:modelValue': [number | null];
}>();

const OTHER = -1;
const MOST = 100_000;
const typing = ref(false);
const field = ref<HTMLInputElement | null>(null);

const options = computed(() => {
  const own = props.modelValue;
  const known = own === null || props.presets.some((p) => p.value === own);
  return [
    ...(known ? props.presets : [...props.presets, { value: own, label: props.describe(own) }].sort((a, b) => a.value - b.value)),
    { value: OTHER, label: t('Other…') },
  ];
});

async function choose(value: number) {
  if (value === OTHER) {
    typing.value = true;
    await nextTick();
    field.value?.select();
    return;
  }
  emit('update:modelValue', value);
}

const typed = () => {
  const n = Math.round(Number(field.value?.value));
  return n >= 1 && n <= MOST ? n : null;
};
</script>

<template>
  <span v-if="typing" class="minutes-field">
    <input
      ref="field" class="field" type="number" min="1" :max="MOST" step="1" :value="modelValue ?? ''" :aria-label="t('{0}, in minutes', label)"
      @input="emit('update:modelValue', typed())" @blur="typing = false" @keydown.enter.prevent="typing = false" @keydown.escape.prevent.stop="typing = false"
    >
    minutes
  </span>
  <AppSelect
    v-else :model-value="modelValue ?? 0" :options="options" :aria-label="label" :block="block"
    placeholder="Choose…" @update:model-value="choose"
  />
</template>

<style scoped>
.minutes-field {
  display: flex;
  align-items: center;
  gap: 6px;
}
.minutes-field > .field {
  width: 80px;
}
</style>
