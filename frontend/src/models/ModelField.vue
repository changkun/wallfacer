<script setup lang="ts">
// Chooses the model that an agent runs on. Among the buttons of a field it is the word "Auto" while
// nothing is chosen, and then the logo of what is, with its name as the tooltip; in a form and in a
// row of a page the name stands beside it. The list has the newest models of each program that runs
// them; certain versions, and any model by its name for a program that has many, are behind a row
// each. Every place in which a model can be chosen has this field.
import { computed, ref, watch } from 'vue';
import type { BoardRules } from '../api/types';
import { t } from '../i18n';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';
import LogoMark from '../ui/LogoMark.vue';
import SearchList from '../ui/SearchList.vue';
import SelectButton from '../ui/SelectButton.vue';
import { foundModels, logoOf, modelName, newestModels, type ModelPage, type ModelRow } from './models';

const model = defineModel<string>({ required: true });
const props = defineProps<{
  label: string;
  /** What no choice is called where it is not the model of the settings. */
  none?: string;
  /** One of the fields of a form. */
  framed?: boolean;
  /** The value of a row on a page: words and an arrow. */
  small?: boolean;
  disabled?: boolean;
  /** The rules that hold where the agent works. */
  rules?: BoardRules | null;
}>();

const config = useConfigStore();
const open = ref(false);
const page = ref<ModelPage>('newest');
const words = ref('');
const trigger = ref<HTMLElement | InstanceType<typeof SelectButton> | null>(null);
const anchor = computed(() => (trigger.value && 'anchor' in trigger.value ? trigger.value.anchor : trigger.value));
watch(open, () => { page.value = 'newest'; });

const standard = computed(() => config.server?.model ?? '');
/** The logo says the account already. */
const standardNote = computed(() => (config.server?.models.some((a) => a.account === standard.value) ? '' : modelName(config.server, standard.value)));
/** None where a sentence stands in the place of a model: "Same as the task". */
const logo = computed(() => ((props.framed || props.small) && props.none && !model.value ? null : logoOf(config.server, model.value)));
const AUTO = t('Auto');
const name = computed(() => modelName(config.server, model.value) || props.none || AUTO);
/** The model that it is now, where nothing is chosen and the console knows it. */
const usual = computed(() => (model.value || props.none ? '' : modelName(config.server, standard.value)));
const title = computed(() => (usual.value ? t('{0}: {1} ({2})', props.label, name.value, usual.value) : t('{0}: {1}', props.label, name.value)));

const BACK = 'back…';
const rows = computed<ModelRow[]>(() => {
  if (page.value !== 'newest') {
    const found = foundModels(config.server, page.value, words.value, model.value, props.rules);
    const back = page.value === 'older' ? t('Older', { as: 'models' }) : modelName(config.server, page.value);
    return words.value.trim() ? found : [{ key: BACK, label: back, opens: 'newest' }, ...found];
  }
  const nothing: ModelRow = props.none ? { key: '', label: props.none } : { key: '', label: AUTO, note: standardNote.value, logo: logoOf(config.server, standard.value) };
  return [nothing, ...newestModels(config.server, model.value, props.rules)];
});
const find = computed(() => (page.value === 'older' ? t('Search or enter a model') : 'provider/model'));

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
  <span class="model-field" :class="{ 'words-only': small }"><SelectButton
    v-if="framed || small" ref="trigger" :small="small" :text="name" :open="open"
    :aria-label="title" :title="title" :disabled="disabled" @click="open = !open" @keydown.down.prevent="open = true"
  ><template v-if="logo" #mark><LogoMark :name="logo" plain :size="15" /></template></SelectButton><button
    v-else ref="trigger" type="button" :class="model ? ['icon-btn', { on: open }] : 'btn quiet'" :aria-label="title" :title="title"
    :disabled="disabled" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open" @keydown.down.prevent="open = true"
  ><LogoMark v-if="model && logo" :name="logo" plain :size="18" /><template v-else>{{ name }} <AppIcon name="chevron-down" :size="14" /></template></button>
  <SearchList
    v-model:open="open" v-model:words="words" :anchor="anchor" :items="rows" :bare="page === 'newest'" :current="model"
    label="Search or enter a model" :placeholder="find" list-label="Models" @choose="choose"
  >
    <template #group="{ item }"><LogoMark v-if="item.groupLogo" :name="item.groupLogo" plain :size="14" /> {{ item.group }}</template>
    <template #row="{ item }">
      <AppIcon v-if="item.opens === 'newest'" name="chevron-left" :size="14" />
      <LogoMark v-else-if="item.logo && item.key" :name="item.logo" plain :size="14" />
      <span class="model-row" :class="{ 'model-row--inside': item.group, 'model-row--noted': item.note }">{{ item.label }}</span>
      <LogoMark v-if="item.logo && !item.key" :name="item.logo" :plain="!!item.note" :size="14" />
      <span v-if="item.note" class="model-row__note" :role="item.why ? 'img' : undefined" :aria-label="item.why" :title="item.why ?? item.note">{{ item.note }}</span>
      <AppIcon v-if="item.opens && item.opens !== 'newest'" class="model-row__more" name="chevron-right" :size="14" />
      <AppIcon v-else-if="item.key === model" name="check" :size="14" />
    </template>
  </SearchList></span>
</template>

<style scoped>
.model-field {
  display: inline-flex;
  flex: none;
}
.model-field:not(.words-only) {
  max-width: 100%;
}
.model-row {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.model-row--inside {
  padding-left: 22px; /* below the name of the program, behind its logo */
}
/* A name that somebody has written can be longer than the row. */
.model-row--noted {
  flex: 1 0 auto;
}
.model-row__note {
  min-width: 0;
  overflow: hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.model-row__more {
  color: var(--ink-3);
}
</style>
