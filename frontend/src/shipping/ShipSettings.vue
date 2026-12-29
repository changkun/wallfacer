<script setup lang="ts">
// How finished work is merged and released, as rows of a card: what each choice does stands
// in its list. A suggestion can have a check before the merge as well. What is typed counts
// when the person leaves the field.
import { ref, watch } from 'vue';
import type { Shipping } from '../api/types.gen';
import AppSelect from '../ui/AppSelect.vue';
import { MERGE, optionsOf, RELEASE } from './choices';

const props = defineProps<{
  shipping: Shipping;
  /** The command that a suggestion runs before a merge. Undefined where the hooks of a workspace have it. */
  check?: string;
  /** What they are about, for those who do not see the page. */
  of: string;
  /** They are a suggestion for others, whose own commands stay where it names none. */
  proposed?: boolean;
}>();
const emit = defineEmits<{ change: [Shipping]; check: [string] }>();

const command = ref('');
// By its text: the server sends the choices again whenever anything of the workspace has changed.
watch(() => props.shipping.command, (now) => { command.value = now; }, { immediate: true });
function change(part: Partial<Shipping>) {
  const next = { ...props.shipping, ...part };
  if ((Object.keys(part) as (keyof Shipping)[]).some((k) => next[k] !== props.shipping[k])) emit('change', next);
}
</script>

<template>
  <div class="rows" role="group" :aria-label="`Merge and release of ${of}`">
    <label v-if="check !== undefined" class="row row-field">
      <span class="row-main"><span class="row-title" title="Must pass before a merge">Check</span></span>
      <input :value="check" class="field ship-command" type="text" aria-label="Check" :placeholder="proposed ? 'Set by each workspace' : 'None'" autocomplete="off" spellcheck="false" @change="emit('check', ($event.target as HTMLInputElement).value.trim())">
    </label>
    <div class="row">
      <span class="row-main"><span class="row-title">Merge</span></span>
      <span class="row-end"><AppSelect :model-value="shipping.land" aria-label="Merge" :options="optionsOf(MERGE)" @update:model-value="change({ land: $event })" /></span>
    </div>
    <div class="row">
      <span class="row-main"><span class="row-title">Release</span></span>
      <span class="row-end"><AppSelect :model-value="shipping.release" aria-label="Release" :options="optionsOf(RELEASE)" @update:model-value="change({ release: $event })" /></span>
    </div>
    <label v-if="shipping.release === 'tag'" class="row row-field">
      <span class="row-main"><span class="row-title" title="Runs in place of pushing the tag. {version} becomes the version.">Command</span></span>
      <input v-model="command" class="field ship-command" type="text" aria-label="Command" :placeholder="proposed ? 'Set by each workspace' : './release.sh {version}'" autocomplete="off" spellcheck="false" @change="change({ command: command.trim() })">
    </label>
  </div>
</template>

<style scoped>
.ship-command {
  font-family: var(--font-mono);
}
.ship-command::placeholder {
  font-family: var(--font-sans);
}
/* After the rows of another group in the same card. */
.rows + .rows {
  border-top: 1px solid var(--rule);
}
</style>
