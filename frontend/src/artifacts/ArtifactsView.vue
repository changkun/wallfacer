<script setup lang="ts">
// The web pages that agents and people have put into the folder artifacts/ of
// the workspace, one at a time, as they look in a browser.
import { computed, onScopeDispose, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { ArtifactInfo, ArtifactList } from '../api/types';
import { api, withAuthToken } from '../api/client';
import { ago, bytes, dateTime } from '../lib/format';
import { basename } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';

const LOOK_AGAIN = 5000;

const route = useRoute();
const router = useRouter();
const config = useConfigStore();
const now = useNow();

const isPage = (a: ArtifactInfo) => /\.html?$/i.test(a.name);
const list = useResource(async (signal) => {
  const { artifacts } = await api<ArtifactList>('GET', '/api/artifacts', undefined, signal);
  const files = artifacts ?? [];
  // The server puts the newest first; what the pages are made of comes last.
  return [...files.filter(isPage), ...files.filter((a) => !isPage(a))];
}, { forgetOn: [() => config.workspaceId] });

const look = () => { if (document.visibilityState !== 'hidden') void list.reload(); };
const timer = setInterval(look, LOOK_AGAIN);
document.addEventListener('visibilitychange', look);
onScopeDispose(() => {
  clearInterval(timer);
  document.removeEventListener('visibilitychange', look);
});

const files = computed(() => list.data.value ?? []);
const path = computed(() => (typeof route.query.file === 'string' ? route.query.file : ''));
const open = (file: string | undefined) => router.replace({ query: { ...route.query, file } });
const current = computed(() => files.value.find((a) => a.path === path.value));

// The address names the open file, so that a newer one does not take its place.
watch([files, path], () => { if (!path.value && files.value.length) void open(files.value[0].path); }, { immediate: true });
watch(() => config.workspaceId, (_, before) => { if (before) void open(undefined); });

/** What the frame shows. It stays when the file changes, for a reload would lose the place in it. */
const shown = ref<ArtifactInfo | null>(null);
watch(current, (file) => { if (file && file.path !== shown.value?.path) shown.value = file; }, { immediate: true });
const frame = computed(() => (shown.value && shown.value.path === path.value ? shown.value : null));
const isNewer = computed(() => !!current.value && !!frame.value && current.value.modified !== frame.value.modified);

const folder = computed(() => `${basename(config.folders[0] ?? '')}/artifacts`);
const about = computed(() => `Web pages from the folder ${folder.value}, such as slides and reports. Agents in Chat and Plan write there; what a task made comes with its merge.`);
const choices = computed(() => files.value.map((a) => ({ value: a.path, label: a.path, hint: `${bytes(a.size)} · ${ago(a.modified, now.value)}` })));
</script>

<template>
  <PageFrame class="artifacts" title="Artifacts" :description="about" width="full">
    <template v-if="files.length" #actions>
      <AppSelect class="artifacts__choice" aria-label="Artifact" placeholder="Choose a file" :model-value="path" :options="choices" @update:model-value="open" />
      <a v-if="current" class="btn ghost" :href="withAuthToken(current.url)" target="_blank" rel="noopener">Open in a new tab <AppIcon name="external" :size="12" /></a>
    </template>
    <LoadState :of="list" failed="The list of artifacts could not be loaded." :is-empty="(all) => !all.length">
      <template #empty>
        <section class="artifacts__none" aria-label="No artifacts">
          <h2>No artifacts yet</h2>
          <p>Ask an agent in <RouterLink class="link" to="/chat">Chat</RouterLink> for a page, for example:</p>
          <blockquote>Make slides about our release plan as one HTML file at artifacts/release-plan.html.</blockquote>
          <p>You can also put an HTML file into {{ folder }} yourself. It is shown here a few seconds later.</p>
        </section>
      </template>
      <template #default>
        <p v-if="path && !current" class="artifacts__note" role="status">
          <AppIcon name="warning" /><span>There is no file {{ path }} in {{ folder }}{{ frame ? ' any more. This is how it was' : '' }}.</span>
        </p>
        <p v-else-if="isNewer" class="artifacts__note" role="status">
          <AppIcon name="refresh" /><span>This file was changed {{ dateTime(current!.modified, now) }}.</span>
          <button type="button" class="btn ghost sm" @click="shown = current!">Show the new version</button>
        </p>
        <iframe
          v-if="frame" :key="`${frame.path} ${frame.modified}`" :src="withAuthToken(frame.url)" :title="frame.path" allow="fullscreen"
          sandbox="allow-scripts allow-same-origin allow-popups allow-forms allow-modals"
        />
      </template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.artifacts {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
  padding-bottom: 20px;
}
.artifacts > :deep(.page__head) {
  flex: none;
  margin-bottom: 4px;
}
.artifacts__choice {
  max-width: min(360px, 100%);
}
.artifacts iframe {
  flex: 1;
  min-height: 320px;
  width: 100%;
  box-sizing: border-box;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  /* A page without colors of its own is black on white, as in a browser. */
  color-scheme: light;
  background: Canvas;
}
.artifacts__note {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.artifacts__none {
  max-width: 60ch;
  color: var(--ink-2);
}
.artifacts__none h2 {
  margin: 0 0 8px;
  font-size: var(--fs-md);
  font-weight: 600;
  color: var(--ink);
}
.artifacts__none p {
  margin: 0;
}
.artifacts__none blockquote {
  margin: 10px 0;
  padding: 10px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
  color: var(--ink);
}
</style>
