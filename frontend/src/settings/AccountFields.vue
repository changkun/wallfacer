<script setup lang="ts">
// The keys and the address that an account can be used with in the place of a sign-in.
import type { EnvConfig } from '../api/types';
import { t } from '../i18n';
import type { Action } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import type { AccountField, AccountSettings, Drafts } from './accountFields';

const props = defineProps<{
  of: AccountSettings; env: EnvConfig; problem: (field: AccountField) => string; removing: Action<[AccountField]>;
}>();
const drafts = defineModel<Drafts>({ required: true });

const valueOf = (f: AccountField) => drafts.value[f.id] ?? (f.kind === 'secret' ? '' : props.env[f.id] ?? '');
const hintIn = (f: AccountField) => (f.kind === 'secret' && props.env[f.id] ? t('Saved: {0}', props.env[f.id]) : f.placeholder ?? t('Not set'));
</script>

<template>
  <div v-for="f in of.fields" :key="f.id" class="row row-field">
    <label class="row-main" :for="`account-${f.id}`">
      <span class="row-title">{{ f.label }}</span>
      <span v-if="problem(f)" class="row-help fields__wrong" role="alert">{{ problem(f) }}</span>
      <a v-else-if="f.page && !env[f.id]" class="row-help link fields__page" :href="f.page" target="_blank" rel="noopener">Create key <AppIcon name="external" :size="12" /></a>
    </label>
    <span class="row-end fields__value">
      <input
        :id="`account-${f.id}`" class="field" :type="f.kind === 'secret' ? 'password' : 'text'" :value="valueOf(f)" :placeholder="hintIn(f)"
        :aria-invalid="!!problem(f)" autocomplete="off" spellcheck="false"
        @input="drafts = { ...drafts, [f.id]: ($event.target as HTMLInputElement).value }"
      >
      <button
        v-if="f.kind === 'secret' && env[f.id]" type="button" class="btn quiet danger" :aria-label="t('Remove {0}', f.name)" :disabled="removing.busy()"
        @click="removing.run(f)"
      >Remove</button>
    </span>
  </div>
  <p v-if="removing.error.value" class="row fields__failed" role="alert">{{ removing.error.value }}</p>
</template>

<style scoped>
.fields__value {
  width: 340px;
}
.fields__value > .field {
  flex: 1;
  min-width: 0;
}
.fields__value > .field[aria-invalid='true'] {
  border-color: var(--err);
}
.fields__page {
  align-self: flex-start;
}
.fields__failed {
  margin: 0;
  font-size: var(--fs-sm);
}
.fields__wrong,
.fields__failed {
  color: var(--err-ink);
}
@container (max-width: 560px) {
  .fields__value {
    width: 66%;
  }
}
</style>
