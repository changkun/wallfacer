<script setup lang="ts">
// The rules as an owner writes them: one row for each, which says nothing until something is
// chosen in it. The repositories come first, since no rule holds without them.
import type { TeamRules } from '../api/types';
import type { ModelAccount, RuleAlone, RuleLand, RuleName, RuleReview } from '../api/types.gen';
import { ACCOUNT } from '../lib/labels';
import { LANDS, LOOKS, MAY } from '../rules/words';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LinesField from '../ui/LinesField.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import RuleRow from './RuleRow.vue';

const props = defineProps<{ rules: TeamRules }>();
const emit = defineEmits<{ change: [TeamRules] }>();
const change = (part: Partial<TeamRules>) => emit('change', { ...props.rules, ...part });

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** '' is a rule that says nothing. */
const choices = <T extends string>(names: Record<T, string>, needs: Partial<Record<T, string>> = {}) => [
  { value: '' as T | '', label: 'No rule' },
  ...(Object.keys(names) as T[]).map((value) => ({ value: value as T | '', label: capital(names[value]), disabled: !!needs[value], hint: needs[value] || undefined })),
];
// Another person sees the change at the host, where there is one to see only with a pull request.
const lands = () => choices<RuleLand>(LANDS, { push: props.rules.review === 'person' ? 'Another person can only review pull requests' : '' });
const looks = () => choices<RuleReview>(LOOKS, { person: props.rules.land === 'push' ? 'Requires a pull request' : '' });
const may = choices<RuleAlone>(MAY);
const ALONE: Record<RuleAlone | '', string> = {
  '': 'Each workspace uses its own settings.',
  nothing: 'No task starts automatically, including scheduled tasks and routines.',
  start: 'Starts tasks from the backlog, the schedule and routines, and fixes failures. People test, review and accept.',
  judge: 'Starts, tests, reviews and syncs tasks. People accept.',
};

const ACCOUNTS = Object.keys(ACCOUNT) as ModelAccount[];
const toggle = (account: ModelAccount) => change({ accounts: ACCOUNTS.filter((a) => props.rules.accounts.includes(a) !== (a === account)) });

/** Whether a rule that says something has exceptions, and what follows when that is changed. */
const excuse = (rule: RuleName, says: unknown) => (says ? {
  exceptions: props.rules.firm.includes(rule) ? 'firm' as const : 'ask' as const,
  onFirm: (firm: boolean) => change({ firm: [...props.rules.firm.filter((r) => r !== rule), ...(firm ? [rule] : [])] }),
} : {});
</script>

<template>
  <SettingsCard title="Repositories">
    <LinesField
      :model-value="rules.repositories" label="Apply to" placeholder="github.com/acme/*"
      help="One repository per line. Use owner/* for all repositories of an owner." @update:model-value="change({ repositories: $event })"
    />
    <LinesField :model-value="rules.except" label="Except" placeholder="github.com/acme/playground" help="One repository per line." @update:model-value="change({ except: $event })" />
  </SettingsCard>

  <SettingsCard title="Work">
    <RuleRow title="Work lands" help="Replaces the setting of the workspace." v-bind="excuse('land', rules.review !== 'person' && rules.land)">
      <AppSelect :model-value="rules.land ?? ''" :options="lands()" aria-label="Work lands" @update:model-value="change({ land: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Review before landing" v-bind="excuse('review', rules.review === 'agent')" :help="rules.review === 'person' ? 'Approval happens on the pull request. Its host decides who can bypass it.' : undefined">
      <AppSelect :model-value="rules.review ?? ''" :options="looks()" aria-label="Review before landing" @update:model-value="change({ review: $event || undefined })" />
    </RuleRow>
    <LinesField
      :model-value="rules.look_at" label="Files a person must review" placeholder="migrations/&#10;*.sql"
      help="One pattern per line, as in .gitignore." @update:model-value="change({ look_at: $event })"
    />
    <RuleRow title="Only owners can release" v-bind="excuse('release', rules.owners_release)">
      <AppSwitch :on="rules.owners_release" label="Only owners can release" hide-label @change="change({ owners_release: $event })" />
    </RuleRow>
    <RuleRow title="Record approval in commits" help="Who accepted the work, and how it was tested and reviewed. Visible to everyone who can read the repository.">
      <AppSwitch :on="rules.recorded" label="Record approval in commits" hide-label @change="change({ recorded: $event })" />
    </RuleRow>
  </SettingsCard>

  <SettingsCard title="Agents">
    <RuleRow title="Automation may" :help="ALONE[rules.alone ?? '']">
      <AppSelect :model-value="rules.alone ?? ''" :options="may" aria-label="Automation may" @update:model-value="change({ alone: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Allowed models" :help="rules.accounts.length ? 'Tasks set to another model use one of these.' : 'All models are allowed.'">
      <span class="accounts" role="group" aria-label="Allowed models">
        <button v-for="a in ACCOUNTS" :key="a" type="button" class="accounts__one" :aria-pressed="rules.accounts.includes(a)" @click="toggle(a)">{{ ACCOUNT[a] }}</button>
      </span>
    </RuleRow>
    <RuleRow
      title="Show member spending to owners"
      :help="rules.spending_hidden ? 'Spending is not collected, and past data is deleted.' : 'Cost and tokens per month, without task details. Members see their own.'"
    >
      <AppSwitch :on="!rules.spending_hidden" label="Show member spending to owners" hide-label @change="change({ spending_hidden: !$event })" />
    </RuleRow>
  </SettingsCard>
</template>

<style scoped>
.accounts {
  display: flex;
  flex-wrap: wrap;
  gap: 3px;
}
.accounts__one {
  height: 26px;
  padding: 0 9px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.accounts__one:hover {
  background: var(--bg-hover);
}
.accounts__one[aria-pressed='true'] {
  background: var(--bg-active);
  color: var(--ink);
}
</style>
