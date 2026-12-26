<script setup lang="ts">
// Who says what is wrong in production: the sources that are connected, and a form for
// another one.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import { ago } from '../lib/format';
import { PRODUCTION_KIND, PRODUCTION_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import SourceForm from './SourceForm.vue';
import { nameOf, useProductionStore, type State } from './production';

const emit = defineEmits<{ close: [] }>();
const { now: resource } = useProductionStore();
const dialog = useDialogStore();
const now = useNow();

type Connected = State['sources'][number];
const sources = computed(() => resource.data.value?.sources ?? []);
const adding = ref(!sources.value.length);

function about({ source, problem, known_at }: Connected): string {
  if (problem) return PRODUCTION_PROBLEM[problem];
  return `${PRODUCTION_KIND[source.kind]} · ${known_at ? `asked ${ago(known_at, now.value)}` : 'no answer yet'}`;
}

const removing = useAction(async ({ source }: Connected) => {
  await api('DELETE', inWorkspace(`/production/sources/${source.id}`));
  await resource.reload();
}, { failed: 'The source is still connected.', key: ({ source }) => source.id });
async function remove(of: Connected) {
  if (await dialog.confirm({
    title: `Remove “${nameOf(of.source)}”?`, message: 'Its errors are not shown any more, and its key is deleted from this computer. Nothing changes at the source.', confirmLabel: 'Remove', danger: true,
  })) await removing.run(of);
}
async function connected() {
  adding.value = false;
  await resource.reload();
}
</script>

<template>
  <AppDialog open title="Sources" description="They say what is wrong with the released app. Wallfacer asks them while the workspace is in use." @close="emit('close')">
    <ul v-if="sources.length" class="sources" aria-label="Connected sources">
      <li v-for="s in sources" :key="s.source.id" class="row">
        <span class="row-main">
          <span class="row-title">{{ nameOf(s.source) }}</span>
          <span class="row-help" :class="{ 'sources__wrong': s.problem }">{{ about(s) }}</span>
          <pre v-if="s.said" class="sources__said" tabindex="0">{{ s.said }}</pre>
        </span>
        <span class="row-end"><button type="button" class="btn quiet danger" :aria-label="`Remove ${nameOf(s.source)}`" :disabled="removing.busy(s.source.id)" @click="remove(s)">Remove</button></span>
      </li>
    </ul>
    <SourceForm v-if="adding" @connected="connected" />
    <button v-else type="button" class="btn quiet sources__more" @click="adding = true">Another source</button>
  </AppDialog>
</template>

<style scoped>
.sources {
  margin: 0 0 12px;
  padding: 0;
  list-style: none;
}
.sources__wrong {
  color: var(--warn-ink);
}
.sources__said {
  overflow: auto;
  max-height: 120px;
  margin: 4px 0 0;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  white-space: pre-wrap;
}
.sources__more {
  margin-left: -8px;
}
</style>
