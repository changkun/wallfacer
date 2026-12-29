<script setup lang="ts">
// A name in the place where it stands, while it is changed. One that was not saved
// stays in the field, with the reason.
import { onMounted, ref } from 'vue';
import { useAction } from './action';
import { isComposing } from './composing';

const props = defineProps<{
  name: string;
  /** What the field is called, as in "Name of the chat". */
  label: string;
  /** What did not happen, as in "The chat was not renamed." */
  failed: string;
  rename: (to: string) => Promise<unknown>;
  /** The name of a file: what comes after its last dot mostly stays, so that is not chosen. */
  file?: boolean;
}>();
const emit = defineEmits<{ done: [] }>();

const before = props.name;
const name = ref(before);
const field = ref<HTMLInputElement | null>(null);
onMounted(() => {
  const end = props.file ? before.lastIndexOf('.') : 0;
  field.value?.focus();
  field.value?.setSelectionRange(0, end > 0 ? end : before.length);
});

const saving = useAction((to: string) => props.rename(to), { failed: props.failed, inline: true });
let left = false;
async function save() {
  const to = name.value.trim();
  if (left) return;
  if (!to || to === before || await saving.run(to)) leave();
}
function leave() {
  if (left) return;
  left = true;
  emit('done');
}
function onKey(e: KeyboardEvent) {
  if (isComposing(e)) return;
  if (e.key === 'Enter') { e.preventDefault(); void save(); }
  if (e.key === 'Escape') { e.preventDefault(); leave(); }
}
</script>

<template>
  <span class="rename" @click.stop>
    <input ref="field" v-model="name" class="field rename__field" :aria-label="label" :aria-invalid="!!saving.error.value" @keydown="onKey" @blur="!saving.error.value && save()">
    <span v-if="saving.error.value" class="rename__error" role="alert">{{ saving.error.value }}</span>
  </span>
</template>

<style scoped>
.rename {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  max-width: 420px;
}
.rename__field {
  width: 100%;
  min-height: max(28px, var(--touch));
  padding: 2px 8px;
}
.rename__error {
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
