<script setup lang="ts">
// The releases of a repository. A tag starts work on GitHub, and a release is out
// only when that has ended, so the newest one shows how far it is.
import { computed, onScopeDispose } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { WorkflowRuns } from '../api/types.gen';
import { date, dateTime, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';
import ShippingRow from './ShippingRow.vue';
import ShippingSection from './ShippingSection.vue';
import TagRuns from './TagRuns.vue';
import { runsFact, type Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
const EVERY_MS = 30_000;
const now = useNow();
const newest = computed(() => props.repository.releases[0]?.tag ?? '');

// Its failure is not shown: the reason why GitHub says nothing is over the page.
const started = useResource(async (signal) => {
  if (!newest.value || !props.repository.known_at) return [];
  const query = new URLSearchParams({ folder: props.repository.folder, tag: newest.value });
  return (await api<Full<WorkflowRuns>>('GET', inWorkspace(`/shipping/runs?${query}`), undefined, signal)).runs;
}, { reloadOn: [() => props.repository.known_at === null], forgetOn: [newest] });
const runs = computed(() => started.data.value ?? []);
const again = setInterval(() => {
  // What a tag starts appears a moment after it.
  const fresh = Date.now() - Date.parse(props.repository.releases[0]?.at ?? '') < 10 * 60_000;
  if (!document.hidden && (runs.value.some((r) => r.state === 'running') || (fresh && !runs.value.length))) void started.reload();
}, EVERY_MS);
onScopeDispose(() => { clearInterval(again); });

const rows = computed(() => props.repository.releases.map((release) => {
  const of = release.tag === newest.value ? runsFact(runs.value) : undefined;
  return { ...release, of, fact: [release.tasks && plural(release.tasks, 'task'), of?.text].filter(Boolean).join(' · ') };
}));
</script>

<template>
  <ShippingSection v-if="rows.length" title="Released">
    <ShippingRow
      v-for="release in rows" :key="release.tag" :dot="release.of?.dot ?? 'ok'" :state="release.of?.text ?? 'Released'" :name="release.tag" :href="release.url || undefined"
      :mark="date(release.at, now)" :fact="release.fact" :hint="dateTime(release.at, now)" :more="release.of ? 'Workflows' : undefined"
    >
      <template #below><TagRuns :runs="runs" /></template>
    </ShippingRow>
  </ShippingSection>
</template>
