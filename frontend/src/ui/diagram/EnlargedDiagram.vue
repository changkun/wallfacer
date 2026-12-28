<script setup lang="ts">
// Shows the enlarged diagram over the page. Mounted once, by the layout, because the text
// that the diagram stands in can be written anew while it is open.
import { ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import AppDialog from '../AppDialog.vue';
import { enlarged } from './enlarged';
import MovableDiagram from './MovableDiagram.vue';

const diagram = ref<InstanceType<typeof MovableDiagram> | null>(null);
const close = () => { enlarged.value = null; };
const route = useRoute();
watch(() => route.fullPath, close);
</script>

<template>
  <!-- It is made when it opens, so that it lies over a dialog that the diagram stands in. -->
  <AppDialog v-if="enlarged" open title="Diagram" size="full" flush :initial-focus="() => diagram?.$el" @close="close">
    <MovableDiagram ref="diagram" :shown="enlarged" />
    <template v-if="enlarged.drawn.links.length" #foot>
      <a v-for="(link, i) in enlarged.drawn.links" :key="i" class="link" :href="link.href" target="_blank" rel="noopener noreferrer">{{ link.name }}</a>
    </template>
  </AppDialog>
</template>
