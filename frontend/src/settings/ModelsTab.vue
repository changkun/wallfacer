<script setup lang="ts">
// The model that agents use when nobody has chosen one for them, the accounts that have
// models, and where the keys of these are kept.
import { computed, ref } from 'vue';
import { t } from '../i18n';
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
useUnsaved(() => unsaved.value, t('Your changes to the accounts are lost.'));

const config = useConfigStore();
const OTHERS = [
  { id: 'review_model', label: t('Reviews'), about: t('For a single reviewer, or the first of several. By default the default model') },
  { id: 'small_model', label: t('Titles'), about: t('Titles, summaries and commit messages. By default a small model of the same account') },
] as const;
const STORES = [
  { value: 'file', label: t('Settings file') },
  { value: 'keyring', label: t('System keyring') },
];

const choosing = useAction((model: string) => save({ model }), { failed: t('The setting was not saved.'), inline: true });
const moving = useAction((to: string) => save({ secret_store: to as EnvChange['secret_store'] }), { failed: t('The setting was not saved.'), inline: true });
</script>

<template>
  <LoadState v-slot="{ value }" :of="env" failed="The settings could not be loaded.">
    <SettingsCard title="Models" bare>
      <div class="row">
        <span class="row-main"><span class="row-title">Default</span></span>
        <span class="row-end">
          <ModelField small :model-value="value.model" label="Default model" none="Auto" :disabled="choosing.busy()" @update:model-value="choosing.run" />
        </span>
      </div>
      <div class="row">
        <span class="row-main"><span class="row-title" title="Where the keys of the accounts are saved">Key storage</span></span>
        <span class="row-end">
          <AppSelect small :model-value="value.secret_store" :options="STORES" aria-label="Key storage" :disabled="moving.busy()" @update:model-value="moving.run" />
        </span>
      </div>
      <template v-for="m in OTHERS" :key="m.id">
        <ChangedSetting v-if="value[m.id]" :label="m.label" :title="m.about" :value="modelName(config.server, value[m.id])" :reset="() => save({ [m.id]: '' })" />
      </template>
      <p v-if="choosing.error.value || moving.error.value" class="row models__error" role="alert">{{ choosing.error.value || moving.error.value }}</p>
    </SettingsCard>
    <SettingsCard title="Accounts">
      <AccountRow v-for="a in ACCOUNTS" :key="a.id" v-model="drafts" :of="a" :env="value" :save="save" :reload="env.reload" />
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
