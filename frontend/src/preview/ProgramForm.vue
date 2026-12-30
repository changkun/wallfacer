<script setup lang="ts">
// The programs of an app, to write down. One line is enough for most; the rest is for
// apps of several programs.
import { computed, ref, useId } from 'vue';
import { ApiError } from '../api/client';
import type { AppProgram } from '../api/types.gen';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { another, placeOf, tidied } from './programs';

const props = defineProps<{
  programs: readonly AppProgram[];
  folders: readonly string[];
  /** What the button says, and what it does. */
  verb: string;
  save: (programs: AppProgram[]) => Promise<unknown>;
}>();
const emit = defineEmits<{ close: [] }>();

const port = useId();
const draft = ref<AppProgram[]>(props.programs.length ? props.programs.map((p) => ({ ...p })) : [another([], props.folders)]);
const several = computed(() => draft.value.length > 1);
const folderOptions = computed(() => props.folders.map((f) => ({ value: f, label: placeOf({ folder: f, within: '' }), hint: f })));

/** The program that the server does not take. */
const wrong = ref(-1);
const saving = useAction(async () => {
  wrong.value = -1;
  try {
    await props.save(tidied(draft.value));
  } catch (e) {
    if (e instanceof ApiError && typeof e.details.program === 'number') wrong.value = e.details.program;
    throw e;
  }
}, { failed: t('The change was not saved.'), inline: true });
async function save() {
  if (await saving.run()) emit('close');
}
const add = () => { draft.value.push(another(draft.value, props.folders)); };
function remove(i: number) {
  draft.value.splice(i, 1);
  wrong.value = -1;
}
</script>

<template>
  <form class="program-form" @submit.prevent="save">
    <fieldset v-for="(p, i) in draft" :key="i" :class="{ 'is-wrong': wrong === i }" :aria-label="several ? t('Program {0}', i + 1) : t('The app')">
      <label v-if="several"><span>Name</span><input v-model="p.name" class="field" type="text" autocomplete="off" spellcheck="false"></label>
      <label>
        <span>Command</span>
        <input v-model="p.start" class="field mono" type="text" placeholder="npm run dev, make run, …" :aria-describedby="i ? undefined : port" autocomplete="off" spellcheck="false">
      </label>
      <small v-if="i === 0" :id="port">Must listen on the port in <code>PORT</code> or <code>{port}</code></small>
      <div class="program-form__line">
        <span>Folder</span>
        <AppSelect v-if="folders.length > 1" v-model="p.folder" aria-label="Folder" :options="folderOptions" />
        <span v-else class="program-form__folder">{{ placeOf({ folder: p.folder, within: '' }) }} /</span>
        <input v-model="p.within" class="field mono" type="text" aria-label="Subfolder" placeholder="Subfolder" autocomplete="off" spellcheck="false">
      </div>
      <label>
        <span title="A file with environment variables">Environment</span>
        <input v-model="p.variables" class="field mono" type="text" placeholder=".env" autocomplete="off" spellcheck="false">
      </label>
      <button v-if="several" type="button" class="icon-btn sm program-form__remove" :aria-label="p.name ? t('Remove {0}', p.name) : t('Remove program')" title="Remove" @click="remove(i)"><AppIcon name="close" :size="13" /></button>
    </fieldset>
    <p v-if="saving.error.value" class="program-form__error" role="alert">{{ saving.error.value }}</p>
    <div class="program-form__foot">
      <button type="button" class="btn quiet at-edge" aria-label="Add program" @click="add"><AppIcon name="add" :size="14" /> Program</button>
      <button type="button" class="btn quiet program-form__cancel" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn" :disabled="saving.busy()">{{ verb }}</button>
    </div>
  </form>
</template>

<style scoped>
.program-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-width: 720px;
  font-size: var(--fs-base);
}
fieldset {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}
fieldset + fieldset {
  padding-top: 14px;
  border-top: 1px solid var(--rule);
}
fieldset.is-wrong .field {
  border-color: var(--err);
}
label,
.program-form__line {
  display: grid;
  grid-template-columns: 148px minmax(0, 1fr);
  align-items: center;
  gap: 2px 8px;
}
.program-form__line {
  grid-template-columns: 148px auto minmax(80px, 1fr);
}
label > span,
.program-form__line > span:first-child {
  color: var(--ink-2);
}
fieldset > small {
  margin: -6px 0 0 156px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.program-form__folder {
  color: var(--ink-3);
}
.field.mono {
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
}
/* The field beside it leaves it its place. */
.program-form__remove {
  position: absolute;
  right: -5px;
}
fieldset:has(.program-form__remove) > label:first-of-type {
  padding-right: 32px;
}
.program-form__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.program-form__cancel {
  margin-left: auto;
}
.program-form__error {
  margin: 0;
  color: var(--err-ink);
}
</style>
