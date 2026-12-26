<script setup lang="ts">
// What the users of the app have at present: whether it answers, and the errors of its
// sources, each with the release that it came with and what becomes of its repair.
import { computed, ref } from 'vue';
import { ago } from '../lib/format';
import { PRODUCTION_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import ShippingSection from '../shipping/ShippingSection.vue';
import AppIcon from '../ui/AppIcon.vue';
import AddressDown from './AddressDown.vue';
import ErrorRow from './ErrorRow.vue';
import { allIsWell, downOf, nameOf, useProductionStore, type State } from './production';

const props = defineProps<{ state: State }>();
defineEmits<{ sources: [] }>();
const { now: { reload } } = useProductionStore();
const now = useNow();

const older = ref(false);
const down = computed(() => downOf(props.state));
const errors = computed(() => props.state.errors.filter((note) => !down.value.some((d) => d.note === note)));
const silent = computed(() => props.state.sources.filter((s) => s.problem || !s.known_at));
const asked = computed(() => {
  const times = props.state.sources.flatMap((s) => (s.known_at ? Date.parse(s.known_at) : []));
  return times.length ? `asked ${ago(Math.min(...times), now.value)}` : undefined;
});
const well = computed(() => (errors.value.length ? '' : allIsWell(props.state)));
</script>

<template>
  <AddressDown v-for="d in down" :key="d.note.fault.id" :note="d.note" :source="d.source" @changed="reload()" />
  <ShippingSection title="In production" :about="asked">
    <template #action><button type="button" class="btn quiet" @click="$emit('sources')">Sources…</button></template>
    <li v-for="s in silent" :key="s.source.id" class="production__line">
      {{ nameOf(s.source) }}: {{ s.problem ? PRODUCTION_PROBLEM[s.problem] : 'There is no answer yet.' }}
      {{ s.problem && s.known_at ? `What is here is from ${ago(s.known_at, now)}.` : '' }}
    </li>
    <ErrorRow v-for="note in errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="reload()" />
    <li v-if="well" class="production__line">{{ well }}</li>
    <li v-if="state.older.length">
      <button type="button" class="btn quiet production__older" :aria-expanded="older" @click="older = !older">
        <AppIcon :name="older ? 'chevron-down' : 'chevron-right'" :size="12" /> {{ state.older.length }} older
      </button>
      <ul v-if="older" class="production__list">
        <ErrorRow v-for="note in state.older" :key="`${note.source} ${note.fault.id}`" :note="note" old @changed="reload()" />
      </ul>
    </li>
  </ShippingSection>
</template>

<style scoped>
.production__line {
  padding: 8px 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.production__older {
  margin-left: 2px;
}
.production__list {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
