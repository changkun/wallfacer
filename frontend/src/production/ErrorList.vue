<script setup lang="ts">
// The errors of the released app that nobody has to do anything about at present: those that
// are being repaired and those that are old, and how the sources answer.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { ago, sentences } from '../lib/format';
import { PRODUCTION_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import ShippingSection from '../shipping/ShippingSection.vue';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import ErrorRow from './ErrorRow.vue';
import { allIsWell, nameOf, type State } from './production';

const props = defineProps<{ state: State }>();
defineEmits<{ sources: []; changed: [] }>();
const now = useNow();

const older = ref(false);
const errors = computed(() => props.state.errors.filter((note) => !note.waits));
const silent = computed(() => props.state.sources.filter((s) => s.problem || !s.known_at));
const well = computed(() => (props.state.errors.length ? '' : allIsWell(props.state)));
const asked = computed(() => {
  const times = props.state.sources.flatMap((s) => (s.known_at ? Date.parse(s.known_at) : []));
  return times.length ? t('Checked {0}', ago(Math.min(...times), now.value)) : '';
});
type Asked = State['sources'][number];
const said = ({ problem, known_at }: Asked) => (!problem ? t('Not checked yet.')
  : sentences(PRODUCTION_PROBLEM[problem], known_at ? t('Showing data from {0}.', ago(known_at, now.value)) : ''));
</script>

<template>
  <ShippingSection title="Errors" :about="asked">
    <template #tool><button type="button" class="btn quiet lead" @click="$emit('sources')">Sources…</button></template>
    <template #list>
      <p v-for="s in silent" :key="s.source.id" class="errors__line">
        <StateGlyph glyph="wait" label="" />
        <span>{{ t('{0}: {1}', nameOf(s.source), said(s)) }}</span>
      </p>
      <p v-if="well" class="errors__line"><StateGlyph glyph="done" label="" />{{ well }}</p>
      <ul v-if="errors.length" class="errors__rows">
        <ErrorRow v-for="note in errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="$emit('changed')" />
      </ul>
      <template v-if="state.older.length">
        <button type="button" class="btn quiet at-edge" :aria-expanded="older" @click="older = !older">
          {{ state.older.length }} older <AppIcon :name="older ? 'chevron-up' : 'chevron-down'" :size="12" />
        </button>
        <ul v-if="older" class="errors__rows" aria-label="Older">
          <ErrorRow v-for="note in state.older" :key="`${note.source} ${note.fault.id}`" :note="note" old @changed="$emit('changed')" />
        </ul>
      </template>
    </template>
  </ShippingSection>
</template>

<style scoped>
.errors__line {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: var(--h-control);
  margin: 0;
}
.errors__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
