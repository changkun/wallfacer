<script setup lang="ts">
// Which of the drawings of a workspace is open, and how one comes to be and goes.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { drawingLink, WHITEBOARD } from '../lib/links';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { createDrawing, listDrawings, openFile, type Drawing } from './drawings';
import OpenDrawing from './OpenDrawing.vue';

const route = useRoute();
const router = useRouter();
const list = useResource(listDrawings);
const drawings = computed(() => list.data.value ?? []);

// While another page takes the place of this one, its address names no drawing.
const asked = computed<string>((before) => (route.path === WHITEBOARD ? String(route.query.drawing ?? '') : before ?? ''));
watch([asked, drawings], () => {
  if (!asked.value && drawings.value.length) void router.replace(linkTo(drawings.value[0].id));
}, { immediate: true });
// One that is not in the list may have been made in another window since.
const open = computed<Drawing | null>(() => (asked.value ? drawings.value.find((d) => d.id === asked.value) ?? { id: asked.value, name: 'Drawings' } : null));

const linkTo = (id: string) => ({ ...drawingLink(id), query: { ...route.query, drawing: id } });
async function show(made: Drawing) {
  await list.reload();
  await router.push(linkTo(made.id));
}
const creating = useAction(async () => show(await createDrawing()), { failed: 'The drawing was not created.' });
const opening = useAction(async (file: File) => show(await openFile(file)), { failed: 'The file was not opened.' });
/** The last one makes room for an empty one with the same address, which has to be opened anew. */
const deletions = ref(0);
async function deleted() {
  await list.reload();
  deletions.value++;
  await router.replace(linkTo(drawings.value[0]?.id ?? ''));
}
</script>

<template>
  <LoadState :of="list" failed="The drawings could not be loaded.">
    <OpenDrawing
      v-if="open" :key="`${open.id} ${deletions}`" :drawing="open" :drawings="drawings"
      @open="(id) => router.push(linkTo(id))" @create="creating.run()" @file="opening.run" @renamed="list.reload()" @deleted="deleted"
    />
  </LoadState>
</template>
