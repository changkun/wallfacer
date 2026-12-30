<script setup lang="ts">
// Connects a source of errors. The server asks it once, and keeps it when it answers.
import { computed, reactive, ref, useId } from 'vue';
import { ApiError } from '../api/client';
import type { ProductionKind } from '../api/types.gen';
import { t } from '../i18n';
import { PRODUCTION_KIND } from '../lib/labels';
import { call, type BodyOf } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';

const emit = defineEmits<{ connected: [] }>();
const id = useId();
const workspace = useOpenWorkspaceStore();

const KINDS = (['address', 'sentry', 'command'] as const).map((value) => ({ value, label: PRODUCTION_KIND[value] }));
const kind = ref<ProductionKind>('address');
/** What a person can say about a source, of any kind. */
type Entered = Required<Omit<BodyOf<'POST /production/sources'>, 'kind'>>;
const form = reactive<Entered>({ address: '', organization: '', project: '', environment: '', key: '', command: '', folder: workspace.folders[0] ?? '' });
const folders = computed(() => workspace.folders.map((f) => ({ value: f, label: f.split('/').pop() || f, hint: f })));
const FIELDS: Record<ProductionKind, (keyof Entered)[]> = {
  address: ['address'], sentry: ['organization', 'project', 'environment', 'key'], command: ['command', 'folder'],
};
const NEEDED: Record<ProductionKind, (keyof Entered)[]> = { address: ['address'], sentry: ['organization', 'key'], command: ['command'] };
const ready = computed(() => NEEDED[kind.value].every((field) => form[field].trim()));

/** What the command printed when it failed. */
const said = ref('');
const connecting = useAction(async () => {
  said.value = '';
  const fields = Object.fromEntries(FIELDS[kind.value].map((field) => [field, form[field].trim()]));
  try {
    await call('POST /production/sources', { body: { kind: kind.value, ...fields } });
  } catch (e) {
    if (e instanceof ApiError && typeof e.details.said === 'string') said.value = e.details.said;
    throw e;
  }
}, { failed: t('Nothing was connected.'), inline: true });
async function connect() {
  if (ready.value && await connecting.run()) emit('connected');
}
</script>

<template>
  <form class="source-form" aria-label="Connect a source" @submit.prevent="connect">
    <AppSegments v-model="kind" label="Source type" :options="KINDS" @update:model-value="connecting.clearError()" />
    <label v-if="kind === 'address'">
      <span>URL</span>
      <input v-model="form.address" class="field" type="text" inputmode="url" placeholder="https://…" autocomplete="off" spellcheck="false">
    </label>
    <template v-else-if="kind === 'sentry'">
      <div class="source-form__field">
        <label><span>Organization</span><input v-model="form.organization" class="field" type="text" placeholder="acme" :aria-describedby="`${id}-organization`" autocomplete="off" spellcheck="false"></label>
        <small :id="`${id}-organization`">The slug, or the full URL of a self-hosted Sentry</small>
      </div>
      <div class="source-form__field">
        <label><span>Token</span><input v-model="form.key" class="field" type="password" :aria-describedby="`${id}-token`" autocomplete="off"></label>
        <small :id="`${id}-token`">A personal token with read access to issues and events</small>
      </div>
      <div class="source-form__two">
        <label><span>Project</span><input v-model="form.project" class="field" type="text" placeholder="All" autocomplete="off" spellcheck="false"></label>
        <label><span>{{ t('Environment', { as: 'of an app' }) }}</span><input v-model="form.environment" class="field" type="text" placeholder="All" autocomplete="off" spellcheck="false"></label>
      </div>
    </template>
    <template v-else>
      <div class="source-form__field">
        <label><span>Command</span><input v-model="form.command" class="field mono" type="text" placeholder="./scripts/errors.sh" :aria-describedby="`${id}-command`" autocomplete="off" spellcheck="false"></label>
        <small :id="`${id}-command`">Prints one line of JSON per error, with an <code>id</code> and a <code>title</code>. <RouterLink to="/docs/guide/shipping">Guide</RouterLink></small>
      </div>
      <label v-if="folders.length > 1"><span>Folder</span><AppSelect v-model="form.folder" aria-label="Folder" block :options="folders" /></label>
    </template>
    <div v-if="connecting.error.value" class="source-form__error" role="alert">
      <p>{{ connecting.error.value }}</p>
      <pre v-if="said" tabindex="0">{{ said }}</pre>
    </div>
    <button type="submit" class="btn" :disabled="!ready || connecting.busy()">{{ connecting.busy() ? t('Connecting…') : t('Connect') }}</button>
  </form>
</template>

<style scoped>
.source-form {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  font-size: var(--fs-base);
}
.source-form label,
.source-form__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 100%;
}
.source-form label > span {
  color: var(--ink-2);
  font-weight: var(--fw-medium);
}
.source-form small {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.5;
}
.source-form small a {
  color: var(--ink);
}
.source-form__two {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(180px, 100%), 1fr));
  gap: 12px;
  width: 100%;
}
.source-form__error {
  color: var(--err-ink);
}
.source-form__error p {
  margin: 0;
}
.source-form__error pre {
  overflow: auto;
  max-height: 120px;
  margin: 6px 0 0;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  white-space: pre-wrap;
}
</style>
