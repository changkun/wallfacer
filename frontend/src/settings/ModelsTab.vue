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
import AccountCard from './AccountCard.vue';
import { ACCOUNTS, changeOf, type Drafts } from './accountFields';
import { useEnv, type EnvChange } from './env';
import { useUnsaved } from './unsaved';

const { env, save } = useEnv();

const drafts = ref<Drafts>({});
const unsaved = computed(() => {
  const now = env.data.value;
  return !!now && ACCOUNTS.some((a) => a.fields.some((f) => changeOf(f, now, drafts.value) !== undefined));
});
useUnsaved(() => unsaved.value, 'What you entered for the accounts is lost.');

const config = useConfigStore();
const small = computed(() => modelName(config.server, config.server?.small_model ?? ''));
const models = computed(() => [
  { id: 'model', label: 'Model for work', help: 'Tasks, chats and agents', none: 'The first account that is ready' },
  { id: 'test_model', label: 'Model for tests', help: 'Checks what a task has changed', none: 'The model of the task' },
  { id: 'small_model', label: 'Model for small things', help: 'Titles, summaries and commit messages', none: small.value ? `Default (${small.value})` : 'The model for work' },
] as const);
const STORES = [
  { value: 'file', label: 'Settings file' },
  { value: 'keyring', label: 'Keyring of this computer' },
];

const choosing = useAction((patch: EnvChange) => save(patch), {
  failed: 'The choice was not saved.', inline: true, key: (patch) => Object.keys(patch)[0],
});
</script>

<template>
  <LoadState v-slot="{ value }" :of="env" failed="The settings could not be loaded.">
    <SettingsCard title="Models" bare>
      <div v-for="m in models" :key="m.id" class="row row-stacks">
        <span class="row-main">
          <span class="row-title">{{ m.label }}</span>
          <span class="row-help">{{ m.help }}</span>
        </span>
        <span class="row-end models__choice">
          <ModelField framed :model-value="value[m.id]" :label="m.label" :none="m.none" :disabled="choosing.busy(m.id)" @update:model-value="choosing.run({ [m.id]: $event })" />
        </span>
      </div>
      <p v-if="choosing.error.value" class="row models__error" role="alert">{{ choosing.error.value }}</p>
    </SettingsCard>
    <AccountCard v-for="a in ACCOUNTS" :key="a.id" v-model="drafts" :of="a" :env="value" :save="save" :reload="env.reload" />
    <SettingsCard title="Keys">
      <div class="row">
        <span class="row-main">
          <span class="row-title">Where keys are kept</span>
          <span class="row-help">A keyring has to be unlocked whenever a task starts</span>
        </span>
        <span class="row-end">
          <AppSelect
            :model-value="value.secret_store" :options="STORES" aria-label="Where keys are kept" :disabled="choosing.busy('secret_store')"
            @update:model-value="choosing.run({ secret_store: $event as 'file' | 'keyring' })"
          />
        </span>
      </div>
    </SettingsCard>
  </LoadState>
</template>

<style scoped>
.models__choice {
  display: block; /* so that a field fills it, whatever its value */
  width: 340px; /* as the fields of the accounts */
}
.models__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
@container (max-width: 560px) {
  .models__choice {
    width: 100%;
  }
}
</style>
