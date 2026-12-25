<script setup lang="ts">
// The programs whose agents do the work: which one is used when a task names
// none, where their keys are kept, and each of them.
import { computed, ref } from 'vue';
import type { EnvUpdatePayload, HarnessID } from '../api/types';
import { harnessChoices } from '../harness/choices';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useEnv } from './env';
import HarnessCard from './HarnessCard.vue';
import { changeOf, HARNESS_SETTINGS, type Drafts } from './harnessFields';
import SettingsCard from '../ui/SettingsCard.vue';
import { useUnsaved } from './unsaved';

const config = useConfigStore();
const { env, save } = useEnv();

const drafts = ref<Drafts>({});
const unsaved = computed(() => {
  const now = env.data.value;
  return !!now && HARNESS_SETTINGS.some((h) => h.fields.some((f) => changeOf(f, now, drafts.value) !== undefined));
});
useUnsaved(() => unsaved.value, 'What you entered for the harnesses is lost.');

const harnesses = computed(() => [{ value: '', label: 'Not set (Claude Code)' }, ...harnessChoices(config.server)]);
const STORES = [
  { value: 'file', label: 'Settings file' },
  { value: 'keyring', label: 'Keyring of this computer' },
];

const choosing = useAction((patch: EnvUpdatePayload) => save(patch), {
  failed: 'The choice was not saved.', inline: true, key: (patch) => Object.keys(patch)[0],
});
</script>

<template>
  <LoadState v-slot="{ value }" :of="env" failed="The settings could not be loaded.">
    <SettingsCard title="All harnesses">
      <div class="row">
        <span class="row-main">
          <span class="row-title">Default harness</span>
          <span class="row-help">For tasks and agents that name none.</span>
        </span>
        <span class="row-end">
          <AppSelect
            :model-value="value.default_sandbox ?? ''" :options="harnesses" aria-label="Default harness" :disabled="choosing.busy('default_sandbox')"
            @update:model-value="choosing.run({ default_sandbox: $event as HarnessID | '' })"
          />
        </span>
      </div>
      <div class="row">
        <span class="row-main">
          <span class="row-title">Where keys are kept</span>
          <span class="row-help">A change moves the saved keys and tokens. The keyring has to be unlocked whenever a task starts; on Linux it needs a desktop session.</span>
        </span>
        <span class="row-end">
          <AppSelect
            :model-value="value.secret_store ?? 'file'" :options="STORES" aria-label="Where keys are kept" :disabled="choosing.busy('secret_store')"
            @update:model-value="choosing.run({ secret_store: $event as 'file' | 'keyring' })"
          />
        </span>
      </div>
      <p v-if="choosing.error.value" class="row harness-error" role="alert">{{ choosing.error.value }}</p>
    </SettingsCard>
    <HarnessCard v-for="h in HARNESS_SETTINGS" :key="h.id" v-model="drafts" :of="h" :env="value" :save="save" :reload="env.reload" />
  </LoadState>
</template>

<style scoped>
.harness-error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
