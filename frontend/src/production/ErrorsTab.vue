<script setup lang="ts">
// The errors of the released app that nobody has to do anything about at present: those that
// are being repaired and those that are old, and how the sources answer.
import { computed, ref } from 'vue';
import { ago, plural } from '../lib/format';
import { PRODUCTION_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import ShippingSection from '../shipping/ShippingSection.vue';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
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
const asked = computed(() => {
  const times = props.state.sources.flatMap((s) => (s.known_at ? Date.parse(s.known_at) : []));
  return times.length ? `Asked ${ago(Math.min(...times), now.value)}` : '';
});
</script>

<template>
  <div class="errors__head">
    <p v-if="well"><StateGlyph glyph="done" label="" />{{ well }}</p>
    <p v-else-if="waiting">{{ plural(waiting, 'new error') }} above</p>
    <span class="errors__asked">{{ asked }}</span>
    <button type="button" class="btn quiet" @click="$emit('sources')">Sources…</button>
  </div>
  <p v-for="s in silent" :key="s.source.id" class="errors__silent">
    <StateGlyph glyph="wait" label="" />
    <span>{{ nameOf(s.source) }}: {{ s.problem ? PRODUCTION_PROBLEM[s.problem] : 'There is no answer yet.' }} {{ s.problem && s.known_at ? `The list is from ${ago(s.known_at, now)}.` : '' }}</span>
  </p>
  <ShippingSection v-if="errors.length" title="In repair">
    <ErrorRow v-for="note in errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="$emit('changed')" />
  </ShippingSection>
  <template v-if="state.older.length">
    <button type="button" class="btn quiet at-edge errors__older" :aria-expanded="older" @click="older = !older">
      <AppIcon :name="older ? 'chevron-down' : 'chevron-right'" :size="12" /> {{ state.older.length }} older
    </button>
    <ShippingSection v-if="older" title="Older" bare>
      <ErrorRow v-for="note in state.older" :key="`${note.source} ${note.fault.id}`" :note="note" old @changed="$emit('changed')" />
    </ShippingSection>
  </template>
</template>

<style scoped>
.errors__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  margin-bottom: 8px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.errors__head p,
.errors__silent {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  color: var(--ink-2);
}
.errors__silent {
  margin-bottom: 10px;
  font-size: var(--fs-base);
}
.errors__asked {
  margin-left: auto;
  font-size: var(--fs-sm);
}
.errors__older {
  margin-top: 10px;
}
</style>
