<script setup lang="ts">
// The drawings of the workspace, one at a time: the one that the address names,
// else the one that was changed last.
import { watch } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { NOTES, WHITEBOARD } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOneThing } from '../ui/bar';
import WorkspaceDrawings from './WorkspaceDrawings.vue';

const phone = useMedia(PHONE);
// Excalidraw has its own tools at the foot of a phone, and the tabs of the Library have no room.
useOneThing(() => (phone.value ? { label: t('Library'), to: NOTES } : undefined));

const workspace = useOpenWorkspaceStore();
const router = useRouter();
// Another workspace does not have the drawing.
watch(() => workspace.id, (_, before) => { if (before) void router.replace(WHITEBOARD); }, { flush: 'sync' });
</script>

<template>
  <WorkspaceDrawings v-if="workspace.id" :key="workspace.id" />
</template>
