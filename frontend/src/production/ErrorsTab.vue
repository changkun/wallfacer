<script setup lang="ts">
// What the users of the app have at present and nobody has to do anything about: errors that
// are being repaired or are old, and how its sources answer.
import { computed, ref } from 'vue';
import { ago, plural } from '../lib/format';
import { PRODUCTION_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import ShippingFold from '../shipping/ShippingFold.vue';
import AppIcon from '../ui/AppIcon.vue';
import ErrorRow from './ErrorRow.vue';
import { allIsWell, nameOf, waitsForMe, type State } from './production';

const props = defineProps<{ state: State }>();
defineEmits<{ sources: []; changed: [] }>();
const now = useNow();

const older = ref(false);
const errors = computed(() => props.state.errors.filter((note) => !waitsForMe(note)));
const waiting = computed(() => props.state.errors.length - errors.value.length);
const silent = computed(() => props.state.sources.filter((s) => s.problem || !s.known_at));
const well = computed(() => (props.state.errors.length ? '' : allIsWell(props.state)));
const about = computed(() => [
  waiting.value && plural(waiting.value, 'new error'), errors.value.length && `${plural(errors.value.length, 'error')} in repair`,
  silent.value.length ? `${plural(silent.value.length, 'source')} without an answer` : well.value,
].filter(Boolean).join(' · '));
const asked = computed(() => {
  const times = props.state.sources.flatMap((s) => (s.known_at ? Date.parse(s.known_at) : []));
  return times.length ? `Asked ${ago(Math.min(...times), now.value)}` : '';
});
</script>

<template>
  <ShippingFold title="In production" :about="about">
    <ul class="production">
      <li v-for="s in silent" :key="s.source.id" class="production__line">
        {{ nameOf(s.source) }}: {{ s.problem ? PRODUCTION_PROBLEM[s.problem] : 'There is no answer yet.' }}
        {{ s.problem && s.known_at ? `What is here is from ${ago(s.known_at, now)}.` : '' }}
      </li>
      <ErrorRow v-for="note in errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="$emit('changed')" />
      <li v-if="well" class="production__line">{{ well }}</li>
      <li v-if="state.older.length">
        <button type="button" class="btn quiet" :aria-expanded="older" @click="older = !older">
          <AppIcon :name="older ? 'chevron-down' : 'chevron-right'" :size="12" /> {{ state.older.length }} older
        </button>
        <ul v-if="older" class="production">
          <ErrorRow v-for="note in state.older" :key="`${note.source} ${note.fault.id}`" :note="note" old @changed="$emit('changed')" />
        </ul>
      </li>
      <li class="production__line">{{ asked }} <button type="button" class="btn quiet" @click="$emit('sources')">Sources…</button></li>
    </ul>
  </ShippingFold>
</template>

<style scoped>
.production {
  margin: 0;
  padding: 0;
  list-style: none;
}
.production__line {
  padding: 6px 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
