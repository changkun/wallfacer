<script setup lang="ts">
// The programs of an app, to write down. One line is enough for most; the rest is for
// apps of several programs, or with something to prepare.
import { computed, ref } from 'vue';
import { ApiError } from '../api/client';
import type { AppProgram } from '../api/types.gen';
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
}, { failed: 'The change was not saved.', inline: true });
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
    <fieldset v-for="(p, i) in draft" :key="i" :class="{ 'is-wrong': wrong === i }" :aria-label="several ? `Program ${i + 1}` : 'The app'">
      <label v-if="several"><span>Name</span><input v-model="p.name" class="field" type="text" autocomplete="off" spellcheck="false"></label>
      <label>
        <span>Start with</span>
        <input v-model="p.start" class="field mono" type="text" placeholder="npm run dev, make run, …" autocomplete="off" spellcheck="false">
        <small v-if="i === 0">The port is in PORT, and <code>{port}</code> in the command becomes it.</small>
      </label>
      <div class="program-form__line">
        <span>In</span>
        <AppSelect v-if="folders.length > 1" v-model="p.folder" aria-label="Folder of the workspace" :options="folderOptions" />
        <span v-else class="program-form__folder">{{ placeOf({ folder: p.folder, within: '' }) }} /</span>
        <input v-model="p.within" class="field mono" type="text" aria-label="Folder below it" placeholder="the folder itself" autocomplete="off" spellcheck="false">
      </div>
      <label>
        <span>Before that</span>
        <input v-model="p.prepare" class="field mono" type="text" placeholder="npm ci, bundle install, …" autocomplete="off" spellcheck="false">
        <small v-if="i === 0">Once in each working copy, which has no installed packages.</small>
      </label>
      <label>
        <span>Variables</span>
        <input v-model="p.variables" class="field mono" type="text" placeholder=".env" autocomplete="off" spellcheck="false">
        <small v-if="i === 0">A file in your own folder. Only the app gets them, no agent does.</small>
      </label>
      <button v-if="several" type="button" class="icon-btn sm program-form__remove" :aria-label="`Remove ${p.name || 'this program'}`" title="Remove" @click="remove(i)"><AppIcon name="close" :size="13" /></button>
    </fieldset>
    <p v-if="saving.error.value" class="program-form__error" role="alert">{{ saving.error.value }}</p>
    <div class="program-form__foot">
      <button type="button" class="btn quiet" title="An app can need a server and a page" @click="add"><AppIcon name="add" :size="14" /> Another program</button>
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
  max-width: 620px;
  font-size: var(--fs-base);
}
fieldset {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  margin: 0;
  padding: 12px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
}
fieldset.is-wrong {
  border-color: var(--err);
}
label,
.program-form__line {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr);
  align-items: center;
  gap: 2px 8px;
}
.program-form__line {
  grid-template-columns: 88px auto minmax(80px, 1fr);
}
label > span,
.program-form__line > span:first-child {
  color: var(--ink-2);
}
label > small {
  grid-column: 2;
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
/* The first field leaves it its place. */
.program-form__remove {
  position: absolute;
  top: 6px;
  right: 6px;
}
fieldset:has(.program-form__remove) {
  padding-right: 40px;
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
