<script setup lang="ts">
// The models that agents use when nobody has chosen one for them, the accounts that have
// them, and where the keys of these are kept.
import { computed, ref } from 'vue';
import ModelField from '../models/ModelField.vue';
import { modelName } from '../models/models';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import AccountRow from './AccountRow.vue';
import { ACCOUNTS, changeOf, type Drafts } from './accountFields';
import { useEnv, type EnvChange } from './env';
import { useUnsaved } from './unsaved';

const { env, save } = useEnv();

const drafts = ref<Drafts>({});
const unsaved = computed(() => {
  const now = env.data.value;
  return !!now && ACCOUNTS.some((a) => a.fields.some((f) => changeOf(f, now, drafts.value) !== undefined));
});
useUnsaved(() => unsaved.value, 'Your changes to the accounts are lost.');

const config = useConfigStore();
const small = computed(() => modelName(config.server, config.server?.small_model ?? ''));
const models = computed(() => [
  { id: 'model', label: 'Default', name: 'Default model', none: 'First connected account' },
  { id: 'test_model', label: 'Tests', name: 'Model for tests', none: 'Same as the task' },
  { id: 'small_model', label: 'Titles', name: 'Model for titles and summaries', none: small.value ? `Default (${small.value})` : 'Default' },
] as const);
const STORES = [
  { value: 'file', label: 'Settings file' },
  { value: 'keyring', label: 'System keyring' },
];

const choosing = useAction((patch: EnvChange) => save(patch), {
  failed: 'The setting was not saved.', inline: true, key: (patch) => Object.keys(patch)[0],
});
</script>

<template>
  <LoadState v-slot="{ value }" :of="env" failed="The settings could not be loaded.">
    <SettingsCard title="Models" bare>
      <div v-for="m in models" :key="m.id" class="row">
        <span class="row-main"><span class="row-title" :title="m.name">{{ m.label }}</span></span>
        <span class="row-end">
          <ModelField framed :model-value="value[m.id]" :label="m.name" :none="m.none" :disabled="choosing.busy(m.id)" @update:model-value="choosing.run({ [m.id]: $event })" />
        </span>
      </div>
      <p v-if="choosing.error.value" class="row models__error" role="alert">{{ choosing.error.value }}</p>
    </SettingsCard>
    <SettingsCard title="Accounts">
      <AccountRow v-for="a in ACCOUNTS" :key="a.id" v-model="drafts" :of="a" :env="value" :save="save" :reload="env.reload" />
    </SettingsCard>
    <SettingsCard title="Keys" bare>
      <div class="row">
        <span class="row-main"><span class="row-title">Keys</span></span>
        <span class="row-end">
          <AppSelect
            :model-value="value.secret_store" :options="STORES" aria-label="Keys" :disabled="choosing.busy('secret_store')"
            @update:model-value="choosing.run({ secret_store: $event as 'file' | 'keyring' })"
          />
        </span>
      </div>
    </SettingsCard>
  </LoadState>
</template>

<style scoped>
.models__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
