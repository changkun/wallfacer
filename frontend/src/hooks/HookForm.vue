<script setup lang="ts">
// A hook, to write down. The command is enough for most.
import { onMounted, ref } from 'vue';
import type { Hook, HookMoment } from '../api/types.gen';
import { minutes } from '../lib/format';
import { useAction } from '../ui/action';
import MinutesField from '../ui/MinutesField.vue';
import { CHECKOUT, tidied } from './hooks';

const props = defineProps<{ moment: HookMoment; /** Undefined for a new one. */ hook?: Hook; save: (hook: Hook) => Promise<unknown>; remove: () => Promise<unknown> }>();
const emit = defineEmits<{ close: [] }>();

const draft = ref<Hook>({ name: '', within: '', windows: '', run: '', ...props.hook });
const limit = ref<number | null>(props.hook?.minutes ?? 0);
/** The files of `again` as one line. */
const files = ref((props.hook?.again ?? []).join(', '));
const all = ref(Object.keys(props.hook ?? {}).length > 1);
const LIMITS = [{ value: 0, label: 'Default' }, ...[5, 10, 30, 60, 120].map((value) => ({ value, label: minutes(value) }))];

const written = () => tidied({
  ...draft.value, minutes: limit.value ?? 0, again: files.value.split(',').map((file) => file.trim()).filter(Boolean),
});
const saving = useAction(() => props.save(written()), { failed: 'The hook was not saved.', inline: true });
const removing = useAction(() => props.remove(), { failed: 'The hook was not deleted.', inline: true });
const closeAfter = async (done: Promise<boolean>) => { if (await done) emit('close'); };

const command = ref<HTMLInputElement | null>(null);
onMounted(() => command.value?.focus());
</script>

<template>
  <form class="hook-form" :aria-label="hook ? 'Edit hook' : 'New hook'" @submit.prevent="closeAfter(saving.run())">
    <label>
      <span>Command</span>
      <input ref="command" v-model="draft.run" class="field mono" type="text" placeholder="make check, npm test, …" autocomplete="off" spellcheck="false">
    </label>
    <template v-if="all">
      <label>
        <span>Name</span>
        <input v-model="draft.name" class="field" type="text" placeholder="Optional" autocomplete="off">
      </label>
      <label>
        <span>Working directory</span>
        <input v-model="draft.within" class="field mono" type="text" placeholder="Repository root" autocomplete="off" spellcheck="false">
      </label>
      <label>
        <span>Windows command</span>
        <input v-model="draft.windows" class="field mono" type="text" placeholder="Same command" autocomplete="off" spellcheck="false">
      </label>
      <label v-if="moment === CHECKOUT">
        <span>Rerun if changed</span>
        <input v-model="files" class="field mono" type="text" placeholder="package-lock.json, …" autocomplete="off" spellcheck="false">
      </label>
      <div class="hook-form__line">
        <span>Time limit</span>
        <MinutesField v-model="limit" :presets="LIMITS" label="Time limit" />
      </div>
    </template>
    <p v-if="saving.error.value || removing.error.value" class="hook-form__error" role="alert">{{ saving.error.value || removing.error.value }}</p>
    <div class="hook-form__foot">
      <button v-if="hook" type="button" class="btn ghost danger" :disabled="removing.busy()" @click="closeAfter(removing.run())">Delete</button>
      <button v-if="!all" type="button" class="btn quiet at-edge" @click="all = true">More options</button>
      <button type="button" class="btn quiet hook-form__cancel" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn" :disabled="saving.busy()">Save</button>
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
  grid-template-columns: 128px minmax(0, 1fr);
  align-items: center;
  gap: 2px 8px;
}
.hook-form__line {
  justify-items: start;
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
