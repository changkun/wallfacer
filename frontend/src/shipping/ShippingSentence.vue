<script setup lang="ts">
// The choices of how work ships, as a sentence with its open places filled in by
// the person. What is typed is saved when they leave the field.
import { ref, watch } from 'vue';
import type { Shipping } from '../api/types.gen';
import AppSelect from '../ui/AppSelect.vue';
import { LAND_OPTIONS, RELEASE_OPTIONS } from './choices';

const props = defineProps<{
  shipping: Shipping;
  /** What it is about, for those who do not see the page. */
  of: string;
  /** It is a proposal for others, whose own commands stay where it names none. */
  proposed?: boolean;
}>();
const emit = defineEmits<{ change: [Shipping] }>();

const check = ref('');
const command = ref('');
// By what they say: the server tells the choices again whenever anything of the workspace has changed.
watch(() => props.shipping.check, (now) => { check.value = now; }, { immediate: true });
watch(() => props.shipping.command, (now) => { command.value = now; }, { immediate: true });
function change(part: Partial<Shipping>) {
  const next = { ...props.shipping, ...part };
  if ((Object.keys(part) as (keyof Shipping)[]).some((k) => next[k] !== props.shipping[k])) emit('change', next);
}
</script>

<template>
  <div class="sentence" role="group" :aria-label="`How ${of} ships`">
    <p>
      Work lands
      <AppSelect small :model-value="shipping.land" aria-label="How work lands" :options="LAND_OPTIONS" @update:model-value="change({ land: $event })" />
      <template v-if="check">after</template>
      <input
        v-model="check" class="sentence__command" type="text" aria-label="Command that has to pass first" :placeholder="proposed ? 'with the check of each workspace' : 'without a check'" autocomplete="off" spellcheck="false"
        @change="change({ check: check.trim() })"
      >
    </p>
    <p>
      <AppSelect small :model-value="shipping.release" aria-label="What a release is" :options="RELEASE_OPTIONS" @update:model-value="change({ release: $event })" />
      <template v-if="shipping.release === 'tag'">
        made by
        <input
          v-model="command" class="sentence__command" type="text" aria-label="Command that makes the release" :placeholder="proposed ? 'the command of each workspace' : 'Wallfacer'" autocomplete="off" spellcheck="false"
          title="A command of the repository, with {version} in the place of the version" @change="change({ command: command.trim() })"
        >
      </template>
    </p>
  </div>
</template>

<style scoped>
.sentence p {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 4px;
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
}
.sentence p :deep(.select-button) {
  color: var(--ink);
  font-size: inherit;
  font-weight: var(--fw-medium);
}
/* The first word of the second line stands below the one of the first. */
.sentence p:last-child > :first-child {
  margin-left: -8px;
}
.sentence__command {
  min-width: 90px;
  max-width: 100%;
  height: var(--h-control-sm);
  padding: 0 7px;
  border: 1px solid transparent;
  border-radius: var(--r-sm);
  background: var(--bg-hover);
  color: var(--ink);
  font: var(--fs-sm) / 1 var(--font-mono);
  field-sizing: content;
}
.sentence__command::placeholder {
  color: var(--ink-3);
  font: var(--fw-medium) var(--fs-base) / 1 var(--font-sans);
}
.sentence__command:hover {
  background: var(--bg-active);
}
.sentence__command:focus {
  border-color: var(--ink-4);
  outline: none;
  background: var(--bg-card);
}
</style>
