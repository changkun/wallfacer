<script setup lang="ts">
// One of the system prompts: its name and whether it was changed, and its text once it is open.
import { computed, ref } from 'vue';
import type { SystemPrompt } from '../api/types.gen';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import OpenRow from '../ui/OpenRow.vue';
import { matches } from '../ui/shortcuts';

const props = defineProps<{ of: SystemPrompt; name: string; reload: () => Promise<unknown> }>();
/** The text while it differs from the stored one. */
const draft = defineModel<string>();
const dialog = useDialogStore();
const open = ref(false);
const text = computed({
  get: () => draft.value ?? props.of.content,
  set: (typed) => { draft.value = typed === props.of.content ? undefined : typed; },
});
const state = computed(() => (draft.value !== undefined && !open.value ? t('Not saved') : props.of.has_override ? t('Changed') : ''));

const saving = useAction(async () => {
  const sent = text.value;
  await call('PUT /api/system-prompts/{name}', { name: props.of.name, body: { content: sent } });
  await props.reload();
  // What was typed meanwhile is a change of its own.
  if (draft.value === sent) draft.value = undefined;
}, { failed: t('The instructions were not saved.'), done: t('Instructions saved. New agents use them.'), inline: true });

const resetting = useAction(async () => {
  await call('DELETE /api/system-prompts/{name}', { name: props.of.name });
  await props.reload();
  draft.value = undefined;
}, { failed: t('The instructions were not reset.'), done: t('Instructions reset to default.'), inline: true });

async function reset() {
  const sure = await dialog.confirm({
    title: t('Reset instructions?'), message: t('Your text for “{0}” is deleted.', props.name), confirmLabel: t('Reset'), danger: true,
  });
  if (sure) await resetting.run();
}
function discard() {
  draft.value = undefined;
  saving.clearError();
}
function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e)) return;
  e.preventDefault();
  if (draft.value !== undefined) void saving.run();
}
const busy = computed(() => saving.busy() || resetting.busy());
const error = computed(() => saving.error.value || resetting.error.value);
</script>

<template>
  <OpenRow v-model:open="open" :name="name">
    <template #state><span v-if="state" class="row-help">{{ state }}</span></template>
    <div class="row"><MarkdownField v-model="text" class="prompt-row__text" small :rows="6" :label="name" @keydown="onKeydown" /></div>
    <p v-if="error" class="row prompt-row__error" role="alert">{{ error }}</p>
    <footer class="group-foot prompt-row__foot">
      <button v-if="of.has_override" type="button" class="btn quiet danger at-edge prompt-row__reset" :aria-label="t('Reset {0}', name)" title="Use the default" :disabled="busy" @click="reset">Reset</button>
      <button v-if="draft !== undefined" type="button" class="btn quiet" :aria-label="t('Discard the changes to {0}', name)" :disabled="busy" @click="discard">Discard</button>
      <button type="button" class="btn sm" :aria-label="t('Save {0}', name)" :disabled="draft === undefined || busy" @click="saving.run()">{{ saving.busy() ? t('Saving…') : t('Save') }}</button>
    </footer>
  </OpenRow>
</template>

<style scoped>
.prompt-row__text {
  --md-max: 60vh;
  flex: 1;
  min-width: 0;
}
.prompt-row__error {
  margin: 0;
  color: var(--err-ink);
  overflow-wrap: anywhere;
}
.prompt-row__foot {
  justify-content: flex-end;
}
.prompt-row__reset {
  margin-right: auto;
}
</style>
