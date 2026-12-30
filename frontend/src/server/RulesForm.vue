<script setup lang="ts">
// The rules as an owner writes them: one row for each, which says nothing until something is
// chosen in it. The repositories come first, since no rule holds without them.
import type { TeamRules } from '../api/types';
import type { ModelAccount, RuleAlone, RuleLand, RuleName, RuleReview } from '../api/types.gen';
import { t } from '../i18n';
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
  { value: '' as T | '', label: t('No rule') },
  ...(Object.keys(names) as T[]).map((value) => ({ value: value as T | '', label: names[value], disabled: !!needs[value], hint: needs[value] || hints[value] })),
];
const LANDS: Record<RuleLand, string> = { pull: t('Pull request'), pull_merged: t('By person'), push: t('Push') };
const LOOKS: Record<RuleReview, string> = { agent: t('Agent'), person: t('Person', { as: 'reviewer' }) };
const MAY: Record<RuleAlone, string> = { nothing: t('Off'), start: t('Start', { as: 'rule' }) };
// Another person sees the change at the host, where there is one to see only with a pull request.
const lands = () => choices<RuleLand>(LANDS, { push: props.rules.review === 'person' ? t('Another person can only review pull requests') : '' }, { pull_merged: t('In a pull request') });
const looks = () => choices<RuleReview>(LOOKS, { person: props.rules.land === 'push' ? t('Requires a pull request') : '' });
const may = choices<RuleAlone>(MAY);
const RELEASERS = choices({ owners: t('Owners') });
const ALONE: Record<RuleAlone, string> = { nothing: t('Includes schedules and routines.'), start: t('People merge.') };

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
      :model-value="rules.repositories" label="Include" placeholder="github.com/acme/*&#10;github.com/acme-labs/tool"
      @update:model-value="change({ repositories: $event })"
    />
    <LinesField :model-value="rules.except" label="Exclude" placeholder="github.com/acme/playground" @update:model-value="change({ except: $event })" />
  </SettingsCard>

  <SettingsCard title="Work">
    <RuleRow title="Merge" v-bind="excuse('land', rules.review !== 'person' && rules.land)">
      <AppSelect :model-value="rules.land ?? ''" :options="lands()" aria-label="Merge" @update:model-value="change({ land: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Review" v-bind="excuse('review', rules.review === 'agent')" :help="rules.review === 'person' ? t('Approval is on the pull request.') : undefined">
      <AppSelect :model-value="rules.review ?? ''" :options="looks()" aria-label="Review" @update:model-value="change({ review: $event || undefined })" />
    </RuleRow>
    <LinesField
      :model-value="rules.look_at" label="Files" placeholder="migrations/&#10;*.sql"
      help="A person reviews changes in these. Patterns as in .gitignore." @update:model-value="change({ look_at: $event })"
    />
    <RuleRow title="Release" v-bind="excuse('release', rules.owners_release)">
      <AppSelect :model-value="rules.owners_release ? 'owners' : ''" :options="RELEASERS" aria-label="Release" @update:model-value="change({ owners_release: $event === 'owners' })" />
    </RuleRow>
    <RuleRow title="Approval" help="Commits name who approved them.">
      <AppSwitch :on="rules.recorded" label="Approval" hide-label @change="change({ recorded: $event })" />
    </RuleRow>
  </SettingsCard>

  <SettingsCard title="Agents">
    <RuleRow title="Automation" :help="rules.alone && ALONE[rules.alone]">
      <AppSelect :model-value="rules.alone ?? ''" :options="may" aria-label="Automation" @update:model-value="change({ alone: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Models" class="models">
      <span class="accounts" role="group" aria-label="Models">
        <button type="button" class="accounts__one" :aria-pressed="!rules.accounts.length" @click="change({ accounts: [] })">All</button>
        <button v-for="a in ACCOUNTS" :key="a" type="button" class="accounts__one" :aria-pressed="rules.accounts.includes(a)" @click="toggle(a)">{{ ACCOUNT[a] }}</button>
      </span>
    </RuleRow>
    <RuleRow
      title="Track spending"
      :help="rules.spending_hidden ? t('Past data is deleted.') : t('Owners see the monthly cost of each member.')"
    >
      <AppSwitch :on="!rules.spending_hidden" label="Track spending" hide-label @change="change({ spending_hidden: !$event })" />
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
/* On a phone the accounts stand below the name, and their words begin where it does. */
@media (max-width: 860px) {
  .models {
    display: block;
  }
  .models .accounts {
    margin-left: -9px;
  }
}
</style>
