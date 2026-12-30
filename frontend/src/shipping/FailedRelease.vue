<script setup lang="ts">
// A release that was not made by itself, among what waits for the person: why, and of which
// commit. The line has the reason only while it is closed, since it is whole below.
import { computed, ref } from 'vue';
import type { FailedRelease } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import { ago } from '../lib/format';
import { useNow } from '../lib/useNow';
import CommitHash from './CommitHash.vue';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ failed: FailedRelease; folder: string; /** Its name where the page has several repositories. */ of?: string }>();
const now = useNow();
const open = ref(false);
const reason = computed(() => fromServer(props.failed.reason));
</script>

<template>
  <ShippingRow v-model:open="open" dot="err" :name="of ? t('{0} of {1} was not released', failed.version, of) : t('{0} was not released', failed.version)" :fact="open ? '' : reason" :mark="ago(failed.at, now)" opens="reason">
    <template #below>
      <p>{{ reason }}</p>
      <p>Commit: <CommitHash :folder="folder" :commit="failed.commit" /></p>
    </template>
  </ShippingRow>
</template>
