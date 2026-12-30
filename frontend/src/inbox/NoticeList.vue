<script setup lang="ts">
// What the person was told in the last two weeks, below what waits for them: a pop-up goes by
// itself, and is found here after that. What still waits is above and not here a second time.
import { computed } from 'vue';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useInboxStore } from './inbox';
import NoticeRow from './NoticeRow.vue';
import { useToldStore } from './told';

const inbox = useInboxStore();
const told = useToldStore();
const now = useNow();
const all = useResource(async (signal) => (await call('GET /api/notices', { signal })).notices, { reloadOn: [() => told.changes] });
const waits = computed(() => new Set(inbox.items.map((i) => `${i.workspace} ${i.path}`)));
const listed = computed(() => all.data.value?.filter((n) => !waits.value.has(`${n.workspace} ${n.path}`)) ?? []);
</script>

<template>
  <section v-if="listed.length || all.error.value" class="told" aria-label="Notifications">
    <header class="group-head"><h2>Notifications</h2></header>
    <LoadState :of="all" failed="The notifications could not be loaded.">
      <ul class="list-rows">
        <NoticeRow v-for="n in listed" :key="n.id" :notice="n" :now="now" />
      </ul>
    </LoadState>
  </section>
</template>

<style scoped>
.told {
  margin-top: 32px;
}
.told > .group-head {
  padding-inline: 0;
}
</style>
