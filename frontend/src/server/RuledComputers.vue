<script setup lang="ts">
// Which computers have the rules as they are. A rule holds where the computer knows it.
import type { OrganizationRules } from '../api/types';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import SettingsCard from '../ui/SettingsCard.vue';

type Computer = OrganizationRules['computers'][number];
defineProps<{ computers: Computer[]; /** They are those of everybody, and not only one's own. */ all: boolean }>();
const now = useNow();

const stateOf = (c: Computer) => (c.current ? t('Up to date') : c.version ? t('Outdated rules') : t('No rules'));
</script>

<template>
  <SettingsCard title="Computers">
    <div v-for="c in computers" :key="c.id" class="row">
      <div class="row-main">
        <span class="row-title">{{ c.name }}<span v-if="all" class="row-help"> · {{ c.person }}</span></span>
        <span class="row-help">
          <template v-if="c.version">Wallfacer {{ c.version }}</template>
          <template v-else>Update Wallfacer there, or reconnect it, to apply the rules</template>
          · <span :title="dateTime(c.seen, now)">last seen {{ ago(c.seen, now) }}</span>
        </span>
      </div>
      <span class="row-end row-help" :class="{ behind: !c.current }">{{ stateOf(c) }}</span>
    </div>
    <p v-if="!computers.length" class="row row-help none">No computers connected.</p>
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
