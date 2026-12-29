<script setup lang="ts">
// What Wallfacer keeps on this computer, the backups of it, and which version runs. An address
// can name one of the cards, which is brought into view then.
import { onActivated, ref, watch } from 'vue';
import AboutCard from './AboutCard.vue';
import BackupCard from './BackupCard.vue';
import StorageCard from './StorageCard.vue';

const props = defineProps<{ part?: string }>();
const backup = ref<HTMLElement>();
const about = ref<HTMLElement>();
function bringIn() {
  const card = { backup, about }[props.part ?? '']; // Storage is at the top
  card?.value?.scrollIntoView({ block: 'start' });
}
onActivated(bringIn);
watch(() => props.part, bringIn, { flush: 'post' });
</script>

<template>
  <StorageCard />
  <div ref="backup"><BackupCard /></div>
  <div ref="about"><AboutCard /></div>
</template>
