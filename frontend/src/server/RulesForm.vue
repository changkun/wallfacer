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
  { value: '' as T | '', label: 'Not said' },
  ...(Object.keys(names) as T[]).map((value) => ({ value: value as T | '', label: capital(names[value]), disabled: !!needs[value], hint: needs[value] || undefined })),
];
// Another person sees the change at the host, where there is one to see only with a pull request.
const lands = () => choices<RuleLand>(LANDS, { push: props.rules.review === 'person' ? 'Another person looks at pull requests only' : '' });
const looks = () => choices<RuleReview>(LOOKS, { person: props.rules.land === 'push' ? 'Needs pull requests' : '' });
const may = choices<RuleAlone>(MAY);
const ALONE: Record<RuleAlone | '', string> = {
  '': 'Not said, so what each workspace has switched on.',
  nothing: 'No task starts by itself, also not at its date or from a routine.',
  start: 'Tasks of the backlog, at their date, from routines, and to repair what fails. People test, review and accept.',
  judge: 'It starts tasks, tests, reviews and keeps work up to date. People accept.',
};

const ACCOUNTS = Object.keys(ACCOUNT) as ModelAccount[];
const toggle = (account: ModelAccount) => change({ accounts: ACCOUNTS.filter((a) => props.rules.accounts.includes(a) !== (a === account)) });

/** Whether a rule that says something has exceptions, and what follows when that is changed. */
const excuse = (rule: RuleName, says: unknown) => (says ? {
  exceptions: props.rules.firm.includes(rule) ? 'firm' as const : 'ask' as const,
  onFirm: (firm: boolean) => change({ firm: [...props.rules.firm.filter((r) => r !== rule), ...(firm ? [rule] : [])] }),
} : {});
const amount = (e: Event) => Math.max(0, Number((e.target as HTMLInputElement).value) || 0);
</script>

<template>
  <SettingsCard title="Repositories">
    <LinesField
      :model-value="rules.repositories" label="The rules are about" placeholder="github.com/acme/*"
      help="One repository in each line, or all of an owner. The rules hold on the board of each workspace with one of them, and on no other." @update:model-value="change({ repositories: $event })"
    />
    <LinesField :model-value="rules.except" label="Left out" placeholder="github.com/acme/playground" help="One repository in each line." @update:model-value="change({ except: $event })" />
  </SettingsCard>

  <SettingsCard title="Work">
    <RuleRow title="It lands on the main branch" help="In place of what a workspace has chosen." v-bind="excuse('land', rules.review !== 'person' && rules.land)">
      <AppSelect :model-value="rules.land ?? ''" :options="lands()" aria-label="It lands on the main branch" @update:model-value="change({ land: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Before it lands, it is looked at by" v-bind="excuse('review', rules.review === 'agent')" :help="rules.review === 'person' ? 'They approve the pull request at its host. The host has the button to merge it anyway.' : undefined">
      <AppSelect :model-value="rules.review ?? ''" :options="looks()" aria-label="Before it lands, it is looked at by" @update:model-value="change({ review: $event || undefined })" />
    </RuleRow>
    <LinesField
      :model-value="rules.look_at" label="A person always looks at changes in" placeholder="migrations/&#10;*.sql"
      help="One path in each line, as in a .gitignore file. Whoever accepts such work says that they have looked." @update:model-value="change({ look_at: $event })"
    />
    <RuleRow title="Only owners make releases" v-bind="excuse('release', rules.owners_release)">
      <AppSwitch :on="rules.owners_release" label="Only owners make releases" hide-label @change="change({ owners_release: $event })" />
    </RuleRow>
    <RuleRow title="Each commit says who accepted it" help="With the task, and what had tested and reviewed it. Everybody who can read the repository sees it.">
      <AppSwitch :on="rules.recorded" label="Each commit says who accepted it" hide-label @change="change({ recorded: $event })" />
    </RuleRow>
  </SettingsCard>

  <SettingsCard title="Agents">
    <RuleRow title="Without a person, Wallfacer may" :help="ALONE[rules.alone ?? '']">
      <AppSelect :model-value="rules.alone ?? ''" :options="may" aria-label="Without a person, Wallfacer may" @update:model-value="change({ alone: $event || undefined })" />
    </RuleRow>
    <RuleRow title="Code may go to the models of" :help="rules.accounts.length ? 'A task that has chosen another one runs on one of these.' : 'Not said, so to all of them.'">
      <span class="accounts" role="group" aria-label="Code may go to the models of">
        <button v-for="a in ACCOUNTS" :key="a" type="button" class="accounts__one" :aria-pressed="rules.accounts.includes(a)" @click="toggle(a)">{{ ACCOUNT[a] }}</button>
      </span>
    </RuleRow>
    <RuleRow title="A task costs at most" help="In US dollars. It counts what the agents say, and not all of them say it." v-bind="excuse('task_cost', rules.task_cost_usd)">
      <input class="field amount" type="number" min="0" step="any" inputmode="decimal" placeholder="Not said" aria-label="A task costs at most" :value="rules.task_cost_usd || ''" @input="change({ task_cost_usd: amount($event) })">
    </RuleRow>
    <RuleRow title="A member spends in a month at most" help="In US dollars, on their tasks and chats, the same for all." v-bind="excuse('month_cost', rules.month_cost_usd)">
      <input class="field amount" type="number" min="0" step="any" inputmode="decimal" placeholder="Not said" aria-label="A member spends in a month at most" :value="rules.month_cost_usd || ''" @input="change({ month_cost_usd: amount($event) })">
    </RuleRow>
    <RuleRow
      title="Owners see what each member spends"
      :help="rules.spending_hidden ? 'The computers say nothing of it, and what they have said is deleted. A limit for a month counts on each computer alone.' : 'One amount and the tokens for each month, and nothing of which work it was. Members see their own.'"
    >
      <AppSwitch :on="!rules.spending_hidden" label="Owners see what each member spends" hide-label @change="change({ spending_hidden: !$event })" />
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
.amount {
  width: 110px;
  text-align: right;
}
</style>
