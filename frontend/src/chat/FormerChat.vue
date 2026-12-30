<script setup lang="ts">
// An address of the page that the chats had. It leads to the project of the chat that it names,
// which is known once the chats are there, or else to the project that was open last.
import { watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { projectLink } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import LoadingLines from '../ui/LoadingLines.vue';
import { useChatStore } from './chats';

const route = useRoute();
const router = useRouter();
const chats = useChatStore();
const projects = useProjectsStore();

const { chat, thread, view } = route.query;
const named = String(route.params.chat || (chat ?? thread ?? ''));
watch([chats.list.data, chats.list.error], ([list, error]) => {
  // One without a name was the chat that the person had open.
  const id = named || (view === 'chat' ? list?.active : '');
  if (id && !list && !error) return;
  const found = id ? chats.find(id) : undefined;
  void router.replace(found ? projectLink(found.project ?? '', found.id) : projectLink(projects.last()));
}, { immediate: true });
</script>

<template><main class="page"><LoadingLines :lines="3" /></main></template>
