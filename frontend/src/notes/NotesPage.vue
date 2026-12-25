<script setup lang="ts">
// The notes of the workspace: the list of them, or the one that the address names.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { NOTES, noteIn } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import NoteList from './NoteList.vue';
import NotePage from './NotePage.vue';

const route = useRoute();
const workspace = useOpenWorkspaceStore();
// It stays while a note is open, so that one comes back to what was found.
const search = ref('');
// While another page takes the place of this one, its address is no note.
const id = computed<string>((before) => noteIn(route.path) ?? before ?? '');
// Another workspace does not have the note.
const router = useRouter();
watch(() => workspace.id, (_, before) => {
  search.value = '';
  if (before && id.value) void router.replace(NOTES);
});
</script>

<template>
  <NotePage v-if="id" :id="id" :key="`${workspace.id} ${id}`" />
  <NoteList v-else :key="workspace.id" v-model:search="search" />
</template>
