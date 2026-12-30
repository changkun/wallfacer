<script setup lang="ts">
// What the agents of each member have spent in a month on work under the rules: all of them
// for an owner, and a member's own for the member, who reads here that the owners see it too.
import { computed, ref } from 'vue';
import type { Spending } from '../api/types.gen';
import { t } from '../i18n';
import { cost, monthName, tokens } from '../lib/format';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string; organization: string; owner: boolean }>();

const profile = useProfileStore();
const spending = useResource((signal) => profile.ask('GET /api/o/{org}/spending', { org: props.org, signal }));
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
const amount = (s: Spending) => (s.usd ? cost(s.usd) : t('Cost not reported'));
const used = (s: Spending) => (s.usd && s.unpriced
  ? t('{0} tokens, {1} without a cost', tokens(s.tokens), tokens(s.unpriced))
  : t('{0} tokens', tokens(s.tokens)));
</script>

<template>
  <SettingsCard title="Spending">
    <template #state>
      <AppSelect v-if="months.length > 1" small :model-value="month" :options="months" aria-label="Month" @update:model-value="chosen = $event" />
      <span v-else class="row-help">{{ month && monthName(month) }}</span>
    </template>
    <LoadState :of="spending" failed="The spending could not be loaded.">
      <div v-for="m in spent" :key="m.id" class="row">
        <div class="row-main in-line">
          <span class="row-title">{{ m.name }}</span>
          <span class="row-help">{{ used(m.of) }}</span>
        </div>
        <span class="row-end amount">{{ amount(m.of) }}</span>
      </div>
      <div v-if="spent.length > 1" class="row">
        <div class="row-main in-line">
          <span class="row-title">Total</span>
          <span class="row-help">{{ used(all) }}</span>
        </div>
        <span class="row-end amount">{{ amount(all) }}</span>
      </div>
      <p v-if="!spent.length" class="row row-help text">No spending in this month.</p>
    </LoadState>
    <template #foot>
      <p class="row-help text">
        Estimated from the members' computers. Your provider's bill may differ.
        <template v-if="!owner">Owners of {{ organization }} can see these numbers.</template>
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
</style>
