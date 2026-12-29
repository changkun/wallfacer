<script setup lang="ts">
// The rules as an owner writes them: one row for each, which says nothing until something is
// chosen in it. The repositories come first, since no rule holds without them.
import type { TeamRules } from '../api/types';
import type { ModelAccount, RuleAlone, RuleLand, RuleName, RuleReview } from '../api/types.gen';
import { ACCOUNT } from '../lib/labels';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LinesField from '../ui/LinesField.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import RuleRow from './RuleRow.vue';

const props = defineProps<{ rules: TeamRules }>();
const emit = defineEmits<{ change: [TeamRules] }>();
const change = (part: Partial<TeamRules>) => emit('change', { ...props.rules, ...part });

/** '' is a rule that says nothing. */
const choices = <T extends string>(names: Record<T, string>, needs: Partial<Record<T, string>> = {}, hints: Partial<Record<T, string>> = {}) => [
  { value: '' as T | '', label: 'No rule' },
  ...(Object.keys(names) as T[]).map((value) => ({ value: value as T | '', label: names[value], disabled: !!needs[value], hint: needs[value] || hints[value] })),
];
const LANDS: Record<RuleLand, string> = { pull: 'Pull request', pull_merged: 'By person', push: 'Push' };
const LOOKS: Record<RuleReview, string> = { agent: 'Agent', person: 'Person' };
const MAY: Record<RuleAlone, string> = { nothing: 'Off', start: 'Start', judge: 'No merge' };
// Another person sees the change at the host, where there is one to see only with a pull request.
const lands = () => choices<RuleLand>(LANDS, { push: props.rules.review === 'person' ? 'Another person can only review pull requests' : '' }, { pull_merged: 'In a pull request' });
const looks = () => choices<RuleReview>(LOOKS, { person: props.rules.land === 'push' ? 'Requires a pull request' : '' });
const may = choices<RuleAlone>(MAY);
const RELEASERS = choices({ owners: 'Owners' });
const ALONE: Record<RuleAlone | '', string> = {
  '': 'Each workspace uses its own settings.',
  nothing: 'No task starts automatically, including scheduled tasks and routines.',
  start: 'Starts tasks from the backlog, the schedule and routines, and fixes failures. People test, review and merge.',
  judge: 'Starts, tests, reviews and syncs tasks. People merge.',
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
      :model-value="rules.repositories" label="Include" placeholder="github.com/acme/*"
      help="One repository per line. Use owner/* for all repositories of an owner." @update:model-value="change({ repositories: $event })"
    />
    <LinesField :model-value="rules.except" label="Exclude" placeholder="github.com/acme/playground" help="One repository per line." @update:model-value="change({ except: $event })" />
  </SettingsCard>

  <SettingsCard title="Work">
    <RuleRow title="Merge" help="Replaces the setting of the workspace." v-bind="excuse('land', rules.review !== 'person' && rules.land)">
      <AppSelect :model-value="rules.land ?? ''" :options="lands()" aria-label="Merge" @update:model-value="change({ land: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Review" v-bind="excuse('review', rules.review === 'agent')" :help="rules.review === 'person' ? 'Approval happens on the pull request. Its host decides who can bypass it.' : undefined">
      <AppSelect :model-value="rules.review ?? ''" :options="looks()" aria-label="Review" @update:model-value="change({ review: $event || undefined })" />
    </RuleRow>
    <LinesField
      :model-value="rules.look_at" label="Files" placeholder="migrations/&#10;*.sql"
      help="A person reviews changes in these. One pattern per line, as in .gitignore." @update:model-value="change({ look_at: $event })"
    />
    <RuleRow title="Release" v-bind="excuse('release', rules.owners_release)">
      <AppSelect :model-value="rules.owners_release ? 'owners' : ''" :options="RELEASERS" aria-label="Release" @update:model-value="change({ owners_release: $event === 'owners' })" />
    </RuleRow>
    <RuleRow title="Approval" help="Commits record who approved the work, and how it was tested and reviewed. Visible to everyone who can read the repository.">
      <AppSwitch :on="rules.recorded" label="Approval" hide-label @change="change({ recorded: $event })" />
    </RuleRow>
  </SettingsCard>

  <SettingsCard title="Agents">
    <RuleRow title="Automation" :help="ALONE[rules.alone ?? '']">
      <AppSelect :model-value="rules.alone ?? ''" :options="may" aria-label="Automation" @update:model-value="change({ alone: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Models" :help="rules.accounts.length ? 'Tasks set to another model use one of these.' : 'All models are allowed.'">
      <span class="accounts" role="group" aria-label="Models">
        <button v-for="a in ACCOUNTS" :key="a" type="button" class="accounts__one" :aria-pressed="rules.accounts.includes(a)" @click="toggle(a)">{{ ACCOUNT[a] }}</button>
      </span>
    </RuleRow>
    <RuleRow
      title="Spending"
      :help="rules.spending_hidden ? 'Spending is not collected, and past data is deleted.' : 'Owners see the cost and tokens of each member per month, without task details. Members see their own.'"
    >
      <AppSwitch :on="!rules.spending_hidden" label="Spending" hide-label @change="change({ spending_hidden: !$event })" />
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
