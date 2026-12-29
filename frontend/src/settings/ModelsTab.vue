<script setup lang="ts">
// The model that agents use when nobody has chosen one for them, the accounts that have
// models, and where the keys of these are kept.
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
import ChangedSetting from './ChangedSetting.vue';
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
const OTHERS = [
  { id: 'review_model', label: 'Reviews', about: 'For a single reviewer, or the first of several. By default the default model' },
  { id: 'small_model', label: 'Titles', about: 'Titles, summaries and commit messages. By default a small model of the same account' },
] as const;
const STORES = [
  { value: 'file', label: 'Settings file' },
  { value: 'keyring', label: 'System keyring' },
];

const choosing = useAction((model: string) => save({ model }), { failed: 'The setting was not saved.', inline: true });
const moving = useAction((to: string) => save({ secret_store: to as EnvChange['secret_store'] }), { failed: 'The setting was not saved.', inline: true });
</script>

<template>
  <LoadState v-slot="{ value }" :of="env" failed="The settings could not be loaded.">
    <SettingsCard title="Models" bare>
      <div class="row">
        <span class="row-main"><span class="row-title">Default</span></span>
        <span class="row-end">
          <ModelField framed :model-value="value.model" label="Default model" none="First connected account" :disabled="choosing.busy()" @update:model-value="choosing.run" />
        </span>
      </div>
      <template v-for="m in OTHERS" :key="m.id">
        <ChangedSetting v-if="value[m.id]" :label="m.label" :title="m.about" :value="modelName(config.server, value[m.id])" :reset="() => save({ [m.id]: '' })" />
      </template>
      <p v-if="choosing.error.value" class="row models__error" role="alert">{{ choosing.error.value }}</p>
    </SettingsCard>
    <SettingsCard title="Accounts">
      <AccountRow v-for="a in ACCOUNTS" :key="a.id" v-model="drafts" :of="a" :env="value" :save="save" :reload="env.reload" />
      <div class="row">
        <span class="row-main"><span class="row-title">Keys</span></span>
        <span class="row-end">
          <AppSelect :model-value="value.secret_store" :options="STORES" aria-label="Keys" :disabled="moving.busy()" @update:model-value="moving.run" />
        </span>
      </div>
      <p v-if="moving.error.value" class="row models__error" role="alert">{{ moving.error.value }}</p>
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
