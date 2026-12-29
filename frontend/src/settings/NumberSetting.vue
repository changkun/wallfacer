<script setup lang="ts">
// A setting that is a whole number, saved when the person leaves the field. A
// number that cannot be stored is refused here and stays in the field, to be
// corrected.
import { ref, watch } from 'vue';
import { ApiError } from '../api/client';
import { useAction } from '../ui/action';
import { count } from '../lib/format';

const props = defineProps<{
  label: string;
  value: number;
  min: number;
  max?: number;
  /** What the number 0 means here, shown beside it. */
  zero?: string;
  save: (n: number) => Promise<unknown>;
}>();

const typed = ref(String(props.value));
const saved = ref(false);
watch(() => props.value, (n) => { typed.value = String(n); });

const range = (min: unknown, max: unknown) =>
  `Enter a whole number ${typeof max === 'number' ? `from ${count(Number(min))} to ${count(max)}` : `of ${count(Number(min))} or more`}.`;

const saving = useAction(async (n: number) => {
  if (!(n >= props.min && n <= (props.max ?? Infinity))) throw new Error(range(props.min, props.max));
  try {
    await props.save(n);
  } catch (e) {
    if (e instanceof ApiError && 'min' in e.details) throw new Error(range(e.details.min, e.details.max));
    throw e;
  }
}, { failed: 'Not saved.', inline: true });

async function commit() {
  const text = typed.value.trim();
  if (text === String(props.value)) return saving.clearError();
  saved.value = await saving.run(/^-?\d+$/.test(text) ? Number(text) : NaN);
}
</script>

<template>
  <label class="row">
    <span class="row-main">
      <span class="row-title">{{ label }}</span>
      <span v-if="saving.error.value" class="row-help number-setting__wrong" role="alert">{{ saving.error.value }}</span>
    </span>
    <span class="row-end">
      <span class="number-setting__state" role="status">{{ saving.busy() ? 'Saving…' : saved ? 'Saved' : '' }}</span>
      <span v-if="zero && typed.trim() === '0'" class="number-setting__state">{{ zero }}</span>
      <input
        v-model="typed" class="field number-setting__field" type="text" inputmode="numeric" autocomplete="off"
        :aria-invalid="!!saving.error.value" @input="saved = false" @change="commit" @keydown.enter.prevent="commit"
      >
    </span>
  </label>
</template>

<style scoped>
.number-setting__field {
  width: 84px;
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.number-setting__field[aria-invalid='true'] {
  border-color: var(--err);
}
.number-setting__state {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.number-setting__wrong {
  color: var(--err-ink);
}
</style>
