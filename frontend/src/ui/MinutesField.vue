<script setup lang="ts">
// Chooses a length of time in minutes: one of the usual ones from a list, or
// any other, typed.
import { computed, nextTick, ref } from 'vue';
import { minutes } from '../lib/format';
import AppSelect from './AppSelect.vue';

const props = withDefaults(defineProps<{
  /** Null while nothing is chosen. */
  modelValue: number | null;
  presets: { value: number; label: string }[];
  /** The words for null, when that can be chosen. */
  none?: string;
  label: string;
  /** What a value that is not among the presets reads as. */
  describe?: (n: number) => string;
  max?: number;
  block?: boolean;
  small?: boolean;
  disabled?: boolean;
}>(), { describe: minutes, max: 100_000 });
const emit = defineEmits<{
  /** Follows every key, as a form needs it. */
  'update:modelValue': [number | null];
  /** Once the value has been chosen or typed, as something that saves at once needs it. */
  change: [number];
}>();

const NONE = 0;
const OTHER = -1;
const typing = ref(false);
const field = ref<HTMLInputElement | null>(null);

const options = computed(() => {
  const own = props.modelValue;
  const known = own === null || props.presets.some((p) => p.value === own);
  return [
    ...(props.none ? [{ value: NONE, label: props.none }] : []),
    ...(known ? props.presets : [...props.presets, { value: own, label: props.describe(own) }].sort((a, b) => a.value - b.value)),
    { value: OTHER, label: 'Other…' },
  ];
});

async function choose(value: number) {
  if (value === OTHER) {
    typing.value = true;
    await nextTick();
    field.value?.select();
    return;
  }
  emit('update:modelValue', value === NONE ? null : value);
  if (value !== NONE) emit('change', value);
}

const typed = () => {
  const n = Math.round(Number(field.value?.value));
  return n >= 1 && n <= props.max ? n : null;
};
function leave() {
  const n = typed();
  typing.value = false;
  if (n !== null) emit('change', n);
}
</script>

<template>
  <span v-if="typing" class="minutes-field">
    <input
      ref="field" class="field" type="number" min="1" :max="max" step="1" :value="modelValue ?? ''" :aria-label="`${label}, in minutes`"
      @input="emit('update:modelValue', typed())" @blur="leave" @keydown.enter.prevent="leave" @keydown.escape.prevent.stop="typing = false"
    >
    minutes
  </span>
  <AppSelect
    v-else :model-value="modelValue ?? NONE" :options="options" :aria-label="label" :block="block" :small="small" :disabled="disabled"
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
