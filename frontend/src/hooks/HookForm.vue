<script setup lang="ts">
// A hook, to write down: a command, or an instruction for an agent. That alone is enough for most.
import { computed, onMounted, ref } from 'vue';
import { FILES } from '../agents/agentForm';
import type { Hook, HookKind, HookMoment } from '../api/types.gen';
import { t } from '../i18n';
import { minutes } from '../lib/format';
import ModelField from '../models/ModelField.vue';
import { useAction } from '../ui/action';
import AppSegments from '../ui/AppSegments.vue';
import MinutesField from '../ui/MinutesField.vue';
import { CHECKOUT, isAfter, isInstruction, tidied } from './hooks';

const props = defineProps<{ moment: HookMoment; /** Undefined for a new one. */ hook?: Hook; save: (hook: Hook) => Promise<unknown>; remove: () => Promise<unknown> }>();
const emit = defineEmits<{ close: [] }>();

/** What an agent changes after a merge has to be merged as well, so it gets a task of its own. */
const KINDS: { value: HookKind; label: string }[] = [{ value: 'command', label: t('Command') }, { value: 'instruction', label: isAfter(props.moment) ? t('New task') : t('Agent') }];
const ACCESS = FILES.filter((f) => f.value !== 'none');
const LIMITS = [{ value: 0, label: t('Default') }, ...[5, 10, 30, 60, 120].map((value) => ({ value, label: minutes(value) }))];

const kind = ref<HookKind>(props.hook && isInstruction(props.hook) ? 'instruction' : 'command');
const asks = computed(() => kind.value === 'instruction');
const draft = ref({ name: '', run: '', within: '', windows: '', variables: '', ask: '', model: '', ...props.hook });
const access = ref<string>(props.hook?.changes ? 'change' : 'read');
const limit = ref<number | null>(props.hook?.minutes ?? 0);
/** The files of `again` as one line. */
const files = ref((props.hook?.again ?? []).join(', '));
const all = ref(Object.keys(props.hook ?? {}).length > 1);

/** What was written for the other kind is not saved. */
function written(): Hook {
  const { name, run, within, windows, variables, ask, model } = draft.value;
  const own = asks.value
    ? { ask, model, changes: props.moment === 'done' && access.value === 'change' }
    : { run, within, windows, variables, again: files.value.split(/[,，]/).map((file) => file.trim()).filter(Boolean) };
  return tidied({ ...own, name, minutes: limit.value ?? 0 });
}
const missing = computed(() => !(asks.value ? draft.value.ask : draft.value.run).trim());
const saving = useAction(() => props.save(written()), { failed: t('The hook was not saved.'), inline: true });
const removing = useAction(() => props.remove(), { failed: t('The hook was not deleted.'), inline: true });
const closeAfter = async (done: Promise<boolean>) => { if (await done) emit('close'); };

const form = ref<HTMLFormElement | null>(null);
onMounted(() => form.value?.querySelector<HTMLElement>('.field')?.focus());
</script>

<template>
  <form ref="form" class="hook-form" :aria-label="hook ? t('Edit hook') : t('New hook')" @submit.prevent="closeAfter(saving.run())">
    <!-- An agent works on what is there, and at a checkout there is nothing yet. -->
    <AppSegments v-if="moment !== CHECKOUT" v-model="kind" class="hook-form__kind" label="Run" :options="KINDS" />
    <label v-if="asks" class="hook-form__ask">
      <span>Instructions</span>
      <textarea v-model="draft.ask" class="field" rows="3" placeholder="Check that every new option is documented" />
    </label>
    <label v-else>
      <span>Command</span>
      <input v-model="draft.run" class="field mono" type="text" placeholder="npm ci, make check, …" autocomplete="off" spellcheck="false">
    </label>
    <template v-if="all">
      <label>
        <span>Name</span>
        <input v-model="draft.name" class="field" type="text" placeholder="Optional" autocomplete="off">
      </label>
      <template v-if="asks">
        <div v-if="moment === 'done'" class="hook-form__line">
          <span>File access</span>
          <AppSegments v-model="access" label="File access" :options="ACCESS" />
        </div>
        <div class="hook-form__line">
          <span>Model</span>
          <ModelField v-model="draft.model" framed label="Model" none="Same as the task" />
        </div>
      </template>
      <template v-else>
        <label>
          <span>Working directory</span>
          <input v-model="draft.within" class="field mono" type="text" placeholder="Repository root" autocomplete="off" spellcheck="false">
        </label>
        <label>
          <span>Windows command</span>
          <input v-model="draft.windows" class="field mono" type="text" placeholder="Same command" autocomplete="off" spellcheck="false">
        </label>
        <label v-if="moment === CHECKOUT">
          <span title="The hook runs again when one of them has changed">Watched files</span>
          <input v-model="files" class="field mono" type="text" placeholder="package-lock.json, …" autocomplete="off" spellcheck="false">
        </label>
        <label v-if="isAfter(moment)">
          <span title="A file with environment variables">Environment</span>
          <input v-model="draft.variables" class="field mono" type="text" placeholder="~/deploy.env" autocomplete="off" spellcheck="false">
        </label>
      </template>
      <!-- A task has the budget of the workspace. -->
      <div v-if="!(asks && isAfter(moment))" class="hook-form__line">
        <span>Time limit</span>
        <MinutesField v-model="limit" :presets="LIMITS" label="Time limit" />
      </div>
    </template>
    <p v-if="saving.error.value || removing.error.value" class="hook-form__error" role="alert">{{ saving.error.value || removing.error.value }}</p>
    <div class="hook-form__foot">
      <button v-if="hook" type="button" class="btn quiet danger at-edge" :disabled="removing.busy()" @click="closeAfter(removing.run())">Delete</button>
      <button v-if="!all" type="button" class="btn quiet at-edge" @click="all = true">More options</button>
      <button type="button" class="btn quiet hook-form__cancel" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn" :disabled="missing || saving.busy()">Save</button>
    </div>
  </form>
</template>

<style scoped>
.hook-form {
  display: grid;
  gap: 8px;
  font-size: var(--fs-base);
}
label,
.hook-form__line {
  display: grid;
  grid-template-columns: 148px minmax(0, 1fr);
  align-items: center;
  gap: 2px 8px;
}
.hook-form__line,
.hook-form__kind {
  justify-items: start;
  justify-self: start;
}
.hook-form__ask {
  align-items: start;
}
.hook-form__ask > span {
  padding-top: 6px;
}
.hook-form__ask > .field {
  resize: vertical;
}
label > span,
.hook-form__line > span:first-child {
  color: var(--ink-2);
}
.field.mono {
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
}
.field.mono::placeholder {
  font-family: var(--font-sans);
  font-size: var(--fs-base);
}
.hook-form__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.hook-form__cancel {
  margin-left: auto;
}
.hook-form__error {
  margin: 0;
  color: var(--err-ink);
}
@media (max-width: 480px) {
  label,
  .hook-form__line {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
