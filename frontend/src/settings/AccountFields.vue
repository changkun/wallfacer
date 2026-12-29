<script setup lang="ts">
// The keys and the address that an account can be used with in the place of a sign-in. They are
// folded for as long as none is saved.
import { computed, ref } from 'vue';
import type { EnvConfig } from '../api/types';
import type { Action } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import type { AccountField, AccountSettings, Drafts } from './accountFields';

const props = defineProps<{
  of: AccountSettings; env: EnvConfig; problem: (field: AccountField) => string; removing: Action<[AccountField]>;
  /** The program of the account is not there, which no key replaces. */
  missing: boolean;
}>();
const drafts = defineModel<Drafts>({ required: true });

const saved = computed(() => props.of.fields.some((f) => props.env[f.id]));
const title = computed(() => {
  if (!saved.value && !props.missing) return 'Use an API key instead';
  return props.of.fields.some((f) => f.kind === 'address') ? 'API key and base URL' : 'API key';
});
const open = ref(saved.value);

const valueOf = (f: AccountField) => drafts.value[f.id] ?? (f.kind === 'secret' ? '' : props.env[f.id] ?? '');
const hintIn = (f: AccountField) => (f.kind === 'secret' && props.env[f.id] ? `Saved: ${props.env[f.id]}` : f.placeholder ?? '');
</script>

<template>
  <button type="button" class="row clickable fields__fold" :aria-expanded="open" @click="open = !open">
    <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="13" />{{ title }}
  </button>
  <template v-if="open">
    <div v-for="f in of.fields" :key="f.id" class="row row-stacks">
      <label class="row-main" :for="`account-${f.id}`">
        <span class="row-title">{{ f.label }}</span>
        <span v-if="problem(f)" class="row-help fields__wrong" role="alert">{{ problem(f) }}</span>
        <span v-else class="row-help">{{ f.help }}</span>
      </label>
      <span class="row-end fields__value">
        <input
          :id="`account-${f.id}`" class="field" :type="f.kind === 'secret' ? 'password' : 'text'" :value="valueOf(f)" :placeholder="hintIn(f)"
          :aria-invalid="!!problem(f)" autocomplete="off" spellcheck="false"
          @input="drafts = { ...drafts, [f.id]: ($event.target as HTMLInputElement).value }"
        >
        <button
          v-if="f.kind === 'secret' && env[f.id]" type="button" class="btn quiet danger at-end" :aria-label="`Remove the ${f.name}`" :disabled="removing.busy()"
          @click="removing.run(f)"
        >Remove</button>
      </span>
    </div>
    <p v-if="removing.error.value" class="row fields__failed" role="alert">{{ removing.error.value }}</p>
  </template>
</template>

<style scoped>
.fields__fold {
  gap: 6px;
  width: 100%;
  border-width: 1px 0 0;
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-sm);
  text-align: left;
}
.fields__fold > svg {
  flex: none;
  color: var(--ink-3);
}
.fields__fold:focus-visible {
  outline: 2px solid var(--accent-ring);
  outline-offset: -2px;
}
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
    width: 100%;
  }
}
</style>
