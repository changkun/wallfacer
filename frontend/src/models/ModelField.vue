<script setup lang="ts">
// Chooses the model that an agent runs on, by a look at what there is or by its name. Every
// place in which one can be chosen has this field.
import { computed, ref } from 'vue';
import type { BoardRules } from '../api/types';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';
import SearchList from '../ui/SearchList.vue';
import SelectButton from '../ui/SelectButton.vue';
import { modelName, modelRows, type ModelRow } from './models';

const model = defineModel<string>({ required: true });
const props = defineProps<{
  label: string;
  /** What no choice means. Without it, that is the model of the settings. */
  none?: string;
  /** Without a frame, for the content of a page. */
  small?: boolean;
  disabled?: boolean;
  /** The rules that hold where the agent works. */
  rules?: BoardRules | null;
}>();

const config = useConfigStore();
const open = ref(false);
const words = ref('');
const anchor = ref<HTMLElement | null>(null);

const standard = computed(() => modelName(config.server, config.server?.model ?? ''));
const nothing = computed(() => props.none ?? (standard.value ? `Default (${standard.value})` : 'Default'));
const shown = computed(() => modelName(config.server, model.value) || (props.small && !props.none && standard.value) || nothing.value);
const rows = computed<ModelRow[]>(() => [...(words.value.trim() ? [] : [{ key: '', label: nothing.value }]), ...modelRows(config.server, words.value, props.rules)]);

function choose({ key }: ModelRow) {
  open.value = false;
  if (key !== model.value) model.value = key;
}
</script>

<template>
  <span ref="anchor" class="model-field" :class="{ small }">
    <SelectButton :text="shown" :small="small" :open="open" :title="model || undefined" :aria-label="label" :disabled="disabled" @click="open = !open" @keydown.down.prevent="open = true" />
    <SearchList v-model:open="open" v-model:words="words" :anchor="anchor" :items="rows" label="Find a model, or enter its name" placeholder="Find a model, or enter its name" list-label="Models" @choose="choose">
      <template #row="{ item }">
        <span class="model-row">
          <span class="model-row__name">{{ item.label }} <span v-if="item.account" class="model-row__quiet">{{ item.account }}</span></span>
          <span v-if="item.hint" class="model-row__quiet">{{ item.hint }}</span>
        </span>
        <AppIcon v-if="item.key === model" name="check" :size="14" />
      </template>
    </SearchList>
  </span>
</template>

<style scoped>
.model-field {
  display: block;
}
.model-field.small {
  display: inline-block;
}
.model-row {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.model-row__name {
  overflow-wrap: anywhere;
}
.model-row__quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
