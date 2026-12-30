<script setup lang="ts">
// What the open workspace spent in the usual period, in a few words beside the way to
// Analytics. It is asked for when it is shown, and a failure shows nothing: the page
// behind it gives the reason.
import { t, tn } from '../i18n';
import { cost } from '../lib/format';
import { call } from '../stores/call';
import { useOfPeriod, useUsualPeriod } from './period';

const inDays = (spent: string, days: number) => (days ? tn(days, '{1} in {0} day', '{1} in {0} days', spent) : t('{0} in all', spent));
const usual = useUsualPeriod();
const spending = useOfPeriod((given) => call('GET /stats', given), () => usual.value);
</script>

<template>
  <span v-if="spending.data.value">{{ inDays(cost(spending.data.value.figures.total_cost_usd), usual) }}</span>
</template>
