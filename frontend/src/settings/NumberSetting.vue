<script setup lang="ts">
// A setting that is a whole number, saved when the person leaves the field. A
// number that cannot be stored is refused here and stays in the field, to be
// corrected.
import { ref, watch } from 'vue';
import { ApiError } from '../api/client';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import { count } from '../lib/format';

const props = defineProps<{
  label: string;
  /** The longer name, for whoever does not see the heading over the label. */
  name?: string;
  /** Absent while the person has set none. */
  value?: number;
  min: number;
  /** What the number 0 means here, shown beside it. */
  zero?: string;
  /** What holds while there is no number, shown in the empty field. */
  fallback?: string;
  save: (n: number) => Promise<unknown>;
  /** Takes the number away. Without it the field cannot be left empty. */
  clear?: () => Promise<unknown>;
}>();

const shown = () => props.value?.toString() ?? '';
const typed = ref(shown());
const saved = ref(false);
watch(shown, (now) => { typed.value = now; });

function range(min: unknown, max: unknown) {
  const least = count(Number(min));
  if (typeof max !== 'number') return props.clear ? t('Enter a whole number of {0} or more, or leave it empty.', least) : t('Enter a whole number of {0} or more.', least);
  return props.clear ? t('Enter a whole number from {0} to {1}, or leave it empty.', least, count(max)) : t('Enter a whole number from {0} to {1}.', least, count(max));
}

const saving = useAction(async (n: number | null) => {
  if (n === null) return props.clear!();
  if (!(n >= props.min)) throw new Error(range(props.min, undefined));
  try {
    await props.save(n);
  } catch (e) {
    if (e instanceof ApiError && 'min' in e.details) throw new Error(range(e.details.min, e.details.max));
    throw e;
  }
}, { failed: t('Not saved.'), inline: true });

async function commit() {
  const text = typed.value.trim();
  if (text === shown()) return saving.clearError();
  if (!text && props.clear) saved.value = await saving.run(null);
  else saved.value = await saving.run(/^-?\d+$/.test(text) ? Number(text) : NaN);
}
</script>

<template>
  <label class="row">
    <span class="row-main">
      <span class="row-title" :title="name">{{ label }}</span>
      <span v-if="saving.error.value" class="row-help number-setting__wrong" role="alert">{{ saving.error.value }}</span>
    </span>
    <span class="row-end">
      <span class="number-setting__state" role="status">{{ saving.busy() ? t('Saving…') : saved ? t('Saved') : '' }}</span>
      <span v-if="zero && typed.trim() === '0'" class="number-setting__state">{{ zero }}</span>
      <input
        v-model="typed" class="field number-setting__field" type="text" inputmode="numeric" autocomplete="off" :placeholder="fallback" :aria-label="name"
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
