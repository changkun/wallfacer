<script setup lang="ts">
// How the work of the workspace gets to its users: where it is now, and what git
// keeps of the changes that got there.
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import RecordTab from './RecordTab.vue';
import ShippingNow from './ShippingNow.vue';

const TABS = [{ id: 'now', label: 'Now' }, { id: 'record', label: 'Record' }] as const;
</script>

<template>
  <PageFrame title="Shipping">
    <PageTabs label="Shipping" :tabs="TABS">
      <template #default="{ tab }">
        <RecordTab v-if="tab === 'record'" />
        <ShippingNow v-else />
      </template>
    </PageTabs>
  </PageFrame>
</template>
