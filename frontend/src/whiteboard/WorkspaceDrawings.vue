<script setup lang="ts">
// Which of the drawings of a workspace is open, and how one comes to be and goes.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useChatWindowStore } from '../chat/chatWindow';
import { t } from '../i18n';
import { drawingLink, WHITEBOARD } from '../lib/links';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useToastStore } from '../ui/toast';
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
const open = computed<Drawing | null>(() => (asked.value ? drawings.value.find((d) => d.id === asked.value) ?? { id: asked.value, name: t('Drawings') } : null));

const linkTo = (id: string) => ({ ...drawingLink(id), query: { ...route.query, drawing: id } });
async function show(made: Drawing) {
  await list.reload();
  await router.push(linkTo(made.id));
}
const creating = useAction(async () => show(await createDrawing()), { failed: t('The drawing was not created.') });
const opening = useAction(async (file: File) => show(await openFile(file)), { failed: t('The file was not opened.') });
const toasts = useToastStore();
const told = new Set<string>();
/** What the person drew is in a drawing of its own, because somebody else has changed the same one. */
function tell(made: Drawing) {
  if (told.has(made.id)) return;
  told.add(made.id);
  const of = drawings.value.find((d) => d.id === made.beside)?.name ?? '';
  toasts.pushWithAction(t('Your changes to “{0}” are in “{1}”.', of, made.name), t('Open'), () => { void router.push(linkTo(made.id)); });
}
async function beside(made: Drawing) {
  tell(made);
  await list.reload();
}
const chat = useChatWindowStore();
/** An agent may have made a drawing. When it changed one that the person has drawn in, the chat says where that is. */
async function answered() {
  const before = drawings.value;
  await list.reload();
  if (!chat.open) drawings.value.filter((d) => d.beside && !before.some(({ id }) => id === d.id)).forEach(tell);
}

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
      @beside="beside" @answered="answered"
    />
  </LoadState>
</template>
