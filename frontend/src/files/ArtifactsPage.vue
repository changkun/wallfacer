<script setup lang="ts">
// What agents have made to be looked at: slides, reports, charts and pictures. The address names
// the one that is open, and without one the page shows all of them.
import { computed, onMounted } from 'vue';
import { useRoute } from 'vue-router';
import { t } from '../i18n';
import { ARTIFACTS } from '../lib/links';
import { inFolder } from '../lib/paths';
import { NARROW, useMedia } from '../lib/useSize';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useOneThing } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useWhileSeen } from '../ui/whileSeen';
import ArtifactCards from './ArtifactCards.vue';
import { useEditorTabsStore } from './editorTabs';
import FileEditor from './FileEditor.vue';
import { useFileOnTop } from './fileOnTop';
import { useNewArtifact } from './newArtifact';
import { usePagesStore } from './pages';

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const tabs = useEditorTabsStore();
const narrow = useMedia(NARROW);

const EVERY_MS = 5000;
const pages = usePagesStore();
onMounted(() => { if (!pages.list.loading.value) void pages.list.reload(); });
useWhileSeen(pages.list.reload, EVERY_MS);

// While another page takes the place of this one, its address names nothing here.
const asked = computed(() => (route.path === ARTIFACTS && typeof route.query.file === 'string' ? route.query.file : ''));
useFileOnTop({ asked, named: computed(() => inFolder(asked.value, workspace.pagesFolder)) });
useOneThing(() => (asked.value ? { label: t('All artifacts'), to: ARTIFACTS, over: true, afterName: true } : undefined));

/** The list says what of a file a browser can show, so its text does not stand there before. */
const listed = computed(() => pages.list.data.value !== undefined || !!pages.list.error.value);

const begin = useNewArtifact();
</script>

<template>
  <div v-if="asked" class="artifact under-bar">
    <main class="artifact__open">
      <LoadingLines v-if="!listed" class="artifact__loading" :lines="8" />
      <FileEditor v-else-if="tabs.activeId" :key="tabs.activeId" :path="tabs.activeId" on-top alone :narrow="narrow" />
      <p v-else class="artifact__none" role="alert">{{ asked }} is not in this workspace.</p>
    </main>
  </div>
  <PageFrame v-else>
    <template #actions>
      <button type="button" :class="barIsTight ? 'icon-btn' : 'btn quiet'" title="An agent makes it" :aria-label="barIsTight ? t('New') : undefined" @click="begin">
        <AppIcon name="add" :size="barIsTight ? 16 : 14" /><template v-if="!barIsTight"> New</template>
      </button>
    </template>
    <LoadState :of="pages.list" failed="The artifacts could not be loaded." :lines="8" :is-empty="() => !pages.pages.length">
      <template #empty><EmptyPage line="Slides, reports and charts that agents make appear here." /></template>
      <ArtifactCards />
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.artifact {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.artifact__open {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding-top: var(--under-bar);
}
.artifact__loading {
  padding: 14px 20px;
}
.artifact__none {
  margin: auto;
  padding: 24px;
  color: var(--ink-3);
  text-align: center;
}
</style>
