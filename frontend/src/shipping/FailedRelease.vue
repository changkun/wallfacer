<script setup lang="ts">
// A release that was not made by itself, among what waits for the person: why, and of which
// commit. The line has the reason only while it is closed, since it is whole below.
import { ref } from 'vue';
import type { FailedRelease } from '../api/types.gen';
import { ago } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from './ShippingRow.vue';

defineProps<{ failed: FailedRelease; folder: string; /** Its name where the page has several repositories. */ of?: string }>();
const now = useNow();
const open = ref(false);
</script>

<template>
  <ShippingRow v-model:open="open" dot="err" :name="`${failed.version}${of ? ` of ${of}` : ''} was not released`" :fact="open ? '' : failed.reason" :mark="ago(failed.at, now)" more="Reason">
    <template #below>
      <p>{{ failed.reason }}</p>
      <p>Commit: <RouterLink :to="commitLink(folder, failed.commit)"><code>{{ failed.commit.slice(0, 8) }}</code></RouterLink></p>
    </template>
  </ShippingRow>
</template>
