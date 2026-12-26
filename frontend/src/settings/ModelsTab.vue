<script setup lang="ts">
// The models that agents use when nobody has chosen one for them, the accounts that have
// them, and where the keys of these are kept.
import { computed, ref } from 'vue';
import type { EnvUpdatePayload } from '../api/types';
import ModelField from '../models/ModelField.vue';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import AccountCard from './AccountCard.vue';
import { ACCOUNTS, changeOf, type Drafts } from './accountFields';
import { useEnv } from './env';
import { useUnsaved } from './unsaved';

const { env, save } = useEnv();

const drafts = ref<Drafts>({});
const unsaved = computed(() => {
  const now = env.data.value;
  return !!now && ACCOUNTS.some((a) => a.fields.some((f) => changeOf(f, now, drafts.value) !== undefined));
});
useUnsaved(() => unsaved.value, 'What you entered for the accounts is lost.');

const MODELS = [
  { id: 'model', label: 'Model for work', help: 'For tasks, chats and agents that have none of their own.', none: 'The first account that is ready' },
  { id: 'test_model', label: 'Model for tests', help: 'Checks what a task has changed.', none: 'The model of the task' },
  { id: 'small_model', label: 'Model for small things', help: 'Writes titles, summaries and commit messages.', none: 'The model for work' },
] as const;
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
    <SettingsCard title="Models">
      <div v-for="m in MODELS" :key="m.id" class="row row-stacks">
        <span class="row-main">
          <span class="row-title">{{ m.label }}</span>
          <span class="row-help">{{ m.help }}</span>
        </span>
        <span class="row-end models__choice">
          <ModelField :model-value="value[m.id]" :label="m.label" :none="m.none" :disabled="choosing.busy(m.id)" @update:model-value="choosing.run({ [m.id]: $event })" />
        </span>
      </div>
      <p v-if="choosing.error.value" class="row models__error" role="alert">{{ choosing.error.value }}</p>
    </SettingsCard>
    <AccountCard v-for="a in ACCOUNTS" :key="a.id" v-model="drafts" :of="a" :env="value" :save="save" :reload="env.reload" />
    <SettingsCard title="Keys">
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
@media (max-width: 720px) {
  .models__choice {
    width: 100%;
  }
}
</style>
