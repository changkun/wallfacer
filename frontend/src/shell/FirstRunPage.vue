<script setup lang="ts">
// Stands in for a page that needs a workspace while none is open: the first time, and after the
// open one was deleted. It proposes the repository in which the server was started, and any
// other folder is one step further. On a phone the folders are on another computer, so what that
// has open already comes first there.
import { computed, nextTick, ref } from 'vue';
import { PRODUCT } from '../lib/product';
import { PHONE, useMedia } from '../lib/useSize';
import { useWorkspacesStore } from '../stores/workspaces';
import AppIcon from '../ui/AppIcon.vue';
import { usePageHeading } from '../ui/bar';
import BrandMark from '../ui/BrandMark.vue';
import FolderChooser from './FolderChooser.vue';
import FoundFolder from './FoundFolder.vue';
import RecentWorkspaces from './RecentWorkspaces.vue';
import WorkspacesProblem from './WorkspacesProblem.vue';
import { useOpenFolder } from './openFolder';
import { useFolderChoice } from './useFolderChoice';
import { t } from '../i18n';

usePageHeading(() => true);
const phone = useMedia(PHONE);
const workspaces = useWorkspacesStore();
const openFolder = useOpenFolder();
const found = computed(() => workspaces.startedIn);

const failed = t('The folder was not opened.');
const { choose, busy, error } = useFolderChoice((path) => openFolder(path), failed);
/** Whether another folder can be entered. */
const other = ref(false);
const chooser = ref<InstanceType<typeof FolderChooser> | null>(null);
async function enter() {
  other.value = true;
  await nextTick();
  chooser.value?.focus();
}
/** Without a folder that was found this is the main button: the window of the system, or the path where there is none. */
async function browse() {
  await choose();
  if (!workspaces.folderWindow) await enter();
}
</script>

<template>
  <main class="first-run">
    <header class="first-run__product">
      <BrandMark :size="44" />
      <h1>{{ PRODUCT }}</h1>
    </header>
    <WorkspacesProblem />
    <RecentWorkspaces v-if="phone" />
    <FoundFolder v-if="found" :found="found" />
    <div v-else class="first-run__open">
      <button type="button" class="btn lg" :disabled="busy()" @click="browse"><AppIcon name="folder" :size="16" /> Open folder…</button>
      <p v-if="error" class="first-run__wrong" role="alert">{{ error }}</p>
    </div>
    <div v-if="found || workspaces.folderWindow || other" class="first-run__other" :class="{ below: found }">
      <button v-if="found || workspaces.folderWindow" type="button" class="btn quiet" :class="{ 'at-edge': found }" :aria-expanded="other" @click="other ? (other = false) : enter()">
        <AppIcon :name="other ? 'chevron-down' : 'chevron-right'" :size="12" /> {{ found ? t('Other folder') : t('Enter path') }}
      </button>
      <FolderChooser v-if="other" ref="chooser" :label="found ? t('Browse…') : undefined" verb="Open" :failed="failed" :use="(path) => openFolder(path)" />
    </div>
    <RecentWorkspaces v-if="!phone" />
  </main>
</template>

<style scoped>
.first-run {
  display: flex;
  flex-direction: column;
  gap: 20px;
  width: min(520px, 100%);
  margin: 0 auto;
  padding: clamp(32px, 14vh, 140px) 20px calc(40px + var(--foot-room));
}
.first-run__product {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}
.first-run h1 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
}
.first-run__open {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.first-run__other {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}
/* What was found begins at the left, and so does the other way. */
.first-run__other.below {
  align-items: flex-start;
}
.first-run__other > .folder-chooser {
  width: 100%;
}
.first-run__wrong {
  margin: 0;
  color: var(--err-ink);
}
</style>
