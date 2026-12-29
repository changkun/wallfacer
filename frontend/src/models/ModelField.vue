<script setup lang="ts">
// Chooses the model that an agent runs on. The button is the logo of whose model it is, and
// its name is the tooltip; among other controls the name stands beside it. The list has the
// newest models of each account; certain versions and models by their name are behind a row
// each. Every place in which a model can be chosen has this field.
import { computed, ref, watch, type ComponentPublicInstance } from 'vue';
import type { BoardRules } from '../api/types';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';
import LogoMark from '../ui/LogoMark.vue';
import SearchList from '../ui/SearchList.vue';
import SelectButton from '../ui/SelectButton.vue';
import { foundModels, logoOf, modelName, newestModels, type ModelPage, type ModelRow } from './models';

const model = defineModel<string>({ required: true });
const props = defineProps<{
  label: string;
  /** What no choice means. Without it, that is the model of the settings. */
  none?: string;
  /** One of the fields of a form. */
  framed?: boolean;
  /** One of several controls in a line under a text. */
  inline?: boolean;
  disabled?: boolean;
  /** The rules that hold where the agent works. */
  rules?: BoardRules | null;
}>();

const config = useConfigStore();
const open = ref(false);
const page = ref<ModelPage>('newest');
const words = ref('');
const trigger = ref<HTMLElement | ComponentPublicInstance | null>(null);
const anchor = computed(() => (trigger.value && '$el' in trigger.value ? trigger.value.$el as HTMLElement : trigger.value));
watch(open, () => { page.value = 'newest'; });

const standard = computed(() => config.server?.model ?? '');
/** The logo says the account already. */
const standardNote = computed(() => (config.server?.models.some((a) => a.account === standard.value) ? '' : modelName(config.server, standard.value)));
/** None where a sentence stands in the place of a model: "Same as the task". */
const logo = computed(() => (props.framed && props.none && !model.value ? null : logoOf(config.server, model.value)));
const name = computed(() => modelName(config.server, model.value) || props.none || 'Default');
/** What the default one is, where nothing is chosen and the console knows it. */
const usual = computed(() => (name.value === 'Default' ? modelName(config.server, standard.value) : ''));
const shown = computed(() => (usual.value ? `${usual.value}, the default` : name.value));

const BACK = 'back…';
const TITLES = { older: 'Older', others: 'Other providers' };
const rows = computed<ModelRow[]>(() => {
  if (page.value !== 'newest') {
    const found = foundModels(config.server, page.value, words.value, props.rules);
    return words.value.trim() ? found : [{ key: BACK, label: TITLES[page.value], opens: 'newest' }, ...found];
  }
  const nothing: ModelRow = props.none ? { key: '', label: props.none } : { key: '', label: 'Default', note: standardNote.value, logo: logoOf(config.server, standard.value) };
  return [nothing, ...newestModels(config.server, model.value, props.rules)];
});
const find = computed(() => (page.value === 'others' ? 'provider/model' : 'Search or enter a model'));

function choose({ key, opens }: ModelRow) {
  words.value = '';
  if (opens) {
    page.value = opens;
    return;
  }
  open.value = false;
  if (key !== model.value) model.value = key;
}
</script>

<template>
  <span class="model-field"><SelectButton
    v-if="inline" ref="trigger" inline :text="usual || name" :usual="!model" :open="open"
    :aria-label="`${label}: ${shown}`" :title="`${label}: ${shown}`" :disabled="disabled" @click="open = !open" @keydown.down.prevent="open = true"
  ><template v-if="logo" #mark><LogoMark :name="logo" plain :size="15" /></template></SelectButton><button
    v-else ref="trigger" type="button" :class="framed ? 'btn ghost model-field__framed' : ['icon-btn', { on: open }]" :aria-label="`${label}: ${shown}`" :title="`${label}: ${shown}`"
    :disabled="disabled" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open" @keydown.down.prevent="open = true"
  ><LogoMark v-if="logo" :name="logo" plain :size="framed ? 15 : 18" /><template v-if="framed"><span class="model-field__name">{{ name }}</span><AppIcon name="chevron-down" :size="14" /></template></button>
  <SearchList
    v-model:open="open" v-model:words="words" :anchor="anchor" :items="rows" :bare="page === 'newest'" :current="model"
    label="Search or enter a model" :placeholder="find" list-label="Models" @choose="choose"
  >
    <template #group="{ item }"><LogoMark :name="logoOf(config.server, item.key)" plain :size="14" /> {{ item.group }}</template>
    <template #row="{ item }">
      <AppIcon v-if="item.opens === 'newest'" name="chevron-left" :size="14" />
      <LogoMark v-else-if="item.logo && item.key" :name="item.logo" plain :size="14" />
      <span class="model-row" :class="{ 'model-row--inside': item.group }">{{ item.label }}</span>
      <LogoMark v-if="item.logo && !item.key" :name="item.logo" :plain="!!item.note" :size="14" />
      <span v-if="item.note" class="model-row__note" :role="item.why ? 'img' : undefined" :aria-label="item.why" :title="item.why">{{ item.note }}</span>
      <AppIcon v-if="item.key === model" name="check" :size="14" />
      <AppIcon v-else-if="item.opens && item.opens !== 'newest'" class="model-row__more" name="chevron-right" :size="14" />
    </template>
  </SearchList></span>
</template>

<style scoped>
.model-field {
  display: inline-flex;
  flex: none;
  max-width: 100%;
}
.model-field__framed {
  min-width: 0;
}
.model-field__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.model-row {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.model-row--inside {
  padding-left: 22px; /* below the name of the account, behind its logo */
}
.model-row__note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.model-row__more {
  color: var(--ink-3);
}
</style>
