<script setup lang="ts">
// What was written on GitHub about a pull request, once it is loaded.
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import { keepFresh } from '../ui/keepFresh';
import { useResource } from '../ui/resource';
import PullTalk from './PullTalk.vue';
import { TALK_EVERY_MS } from './pullTalk';

const props = defineProps<{ folder: string; number: number; /** What the agent said after it was sent the reviews: a text to begin an answer with. */ answer?: string }>();

const said = keepFresh(useResource(
  (signal) => call('GET /shipping/reviews', { query: { folder: props.folder, number: props.number }, signal }),
  { reloadOn: [() => props.number] },
), () => true, TALK_EVERY_MS);
</script>

<template>
  <LoadState :of="said" :lines="2" failed="The reviews could not be loaded." :is-empty="(got) => !got.reviews.length && !got.comments.length">
    <template #default="{ value }"><PullTalk :folder="folder" :number="number" :said="value" :answer="answer" @posted="said.reload()" /></template>
    <template #empty><p class="reviews__none">No reviews yet.</p></template>
  </LoadState>
</template>

<style scoped>
.reviews__none {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
