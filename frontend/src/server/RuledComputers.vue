<script setup lang="ts">
// Which computers have the rules as they are. A rule holds where the computer knows it.
import type { OrganizationRules } from '../api/types';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import SettingsCard from '../ui/SettingsCard.vue';

type Computer = OrganizationRules['computers'][number];
defineProps<{ computers: Computer[]; /** They are those of everybody, and not only one's own. */ all: boolean }>();
const now = useNow();

const stateOf = (c: Computer) => (c.current ? 'Has the rules' : c.version ? 'Has earlier rules' : 'Does not know the rules');
</script>

<template>
  <SettingsCard :title="all ? 'Computers' : 'Your computers'">
    <div v-for="c in computers" :key="c.id" class="row">
      <div class="row-main">
        <span class="row-title">{{ c.name }}<span v-if="all" class="row-help"> · {{ c.person }}</span></span>
        <span class="row-help">
          <template v-if="c.version">Wallfacer {{ c.version }}</template>
          <template v-else>Its Wallfacer is too old for rules, or has not connected since there are some</template>
          · <span :title="dateTime(c.seen, now)">connected {{ ago(c.seen, now) }}</span>
        </span>
      </div>
      <span class="row-end row-help" :class="{ behind: !c.current }">{{ stateOf(c) }}</span>
    </div>
    <p v-if="!computers.length" class="row row-help none">No computer is connected to this organization.</p>
  </SettingsCard>
</template>

<style scoped>
.none {
  margin: 0;
}
.behind {
  color: var(--warn-ink);
}
</style>
