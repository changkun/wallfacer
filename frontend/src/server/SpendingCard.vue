<script setup lang="ts">
// What the agents of each member have spent in a month on work under the rules: all of them
// for an owner, and a member's own for the member, who reads here that the owners see it too.
import { computed, ref } from 'vue';
import type { OrganizationSpending } from '../api/types';
import type { Spending } from '../api/types.gen';
import { cost, monthName, tokens } from '../lib/format';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string; organization: string; owner: boolean; /** What each may spend in a month, or 0. */ limit: number }>();

const profile = useProfileStore();
const spending = useResource((signal) => profile.ask<OrganizationSpending>('GET', `/api/o/${props.org}/spending`, undefined, signal));
useWhileSeen(spending.reload, 60_000);

const now = computed(() => spending.data.value?.month ?? '');
const chosen = ref('');
const month = computed(() => chosen.value || now.value);
const months = computed(() => [...new Set([now.value, ...(spending.data.value?.members ?? []).flatMap((m) => m.months.map((s) => s.month))])]
  .filter(Boolean).sort().reverse().map((value) => ({ value, label: monthName(value) })));

const spent = computed(() => (spending.data.value?.members ?? []).flatMap((m) => {
  const of = m.months.find((s) => s.month === month.value);
  return of ? [{ ...m, of }] : [];
}));
const all = computed(() => spent.value.reduce<Spending>((sum, { of }) => ({
  month: of.month, usd: sum.usd + of.usd, tokens: sum.tokens + of.tokens, unpriced: sum.unpriced + of.unpriced,
}), { month: '', usd: 0, tokens: 0, unpriced: 0 }));

/** An agent that says no cost has not worked for nothing. */
const amount = (s: Spending) => (s.usd ? cost(s.usd) : 'Cost not reported');
const used = (s: Spending) => `${tokens(s.tokens)} tokens${s.usd && s.unpriced ? `, ${tokens(s.unpriced)} of them without a cost` : ''}`;
/** The limit is the one of today, so it says nothing of an earlier month. */
const limited = computed(() => props.limit > 0 && month.value === now.value);
</script>

<template>
  <SettingsCard :title="owner ? 'What members spend' : 'What you spend'">
    <template #state>
      <AppSelect v-if="months.length > 1" small :model-value="month" :options="months" aria-label="Month" @update:model-value="chosen = $event" />
      <span v-else class="row-help">{{ month && monthName(month) }}</span>
    </template>
    <LoadState :of="spending" failed="What was spent could not be loaded.">
      <div v-for="m in spent" :key="m.id" class="row">
        <div class="row-main">
          <span class="row-title">{{ m.name }}</span>
          <span class="row-help">{{ used(m.of) }}</span>
        </div>
        <span class="row-end amount" :class="{ over: limited && m.of.usd >= limit }">{{ amount(m.of) }}<small v-if="limited && m.of.usd"> of {{ cost(limit) }}</small></span>
      </div>
      <div v-if="spent.length > 1" class="row">
        <div class="row-main">
          <span class="row-title">Together</span>
          <span class="row-help">{{ used(all) }}</span>
        </div>
        <span class="row-end amount">{{ amount(all) }}</span>
      </div>
      <p v-if="!spent.length" class="row row-help text">Nothing has been spent in this month.</p>
    </LoadState>
    <template #foot>
      <p class="row-help text">
        On work in the repositories above, as the computers of the members say it. The bill of the provider is the one that counts.
        <template v-if="!owner">The owners of {{ organization }} see these numbers as well, and nothing of which work it was.</template>
      </p>
    </template>
  </SettingsCard>
</template>

<style scoped>
.text {
  margin: 0;
}
.amount {
  font-variant-numeric: tabular-nums;
}
.amount small {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.over {
  color: var(--warn-ink);
}
</style>
