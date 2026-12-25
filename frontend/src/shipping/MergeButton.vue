<script setup lang="ts">
// Merges a pull request in the way that its repository allows. What reaches the
// branch reaches everybody, so the person confirms what happens at once.
import { computed } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { MergeRequest, MergeWay, ShippingPull } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';

const props = defineProps<{ pull: Full<ShippingPull> & { merge: MergeWay }; folder: string; branch: string }>();
const emit = defineEmits<{ merged: [] }>();

const WAYS = computed<Record<MergeWay, { does: string; done: string }>>(() => ({
  now: { does: `Merge #${props.pull.number} into ${props.branch}`, done: `#${props.pull.number} was merged` },
  when_ready: { does: `GitHub merges #${props.pull.number} when its checks and reviews are complete`, done: `GitHub merges #${props.pull.number} when it is ready` },
  queue: { does: `Add #${props.pull.number} to the merge queue`, done: `#${props.pull.number} is in the merge queue` },
}));
const LABEL: Record<MergeWay, string> = { now: 'Merge', when_ready: 'Merge when ready', queue: 'Add to queue' };

const merging = useAction((body: MergeRequest) => api('POST', inWorkspace('/shipping/merge'), body), {
  failed: `#${props.pull.number} was not merged.`, done: (_, body) => WAYS.value[body.way].done,
});
async function merge() {
  const { number, head, merge: way, title } = props.pull;
  const sure = way !== 'now' || await useDialogStore().confirm({ title: `${WAYS.value.now.does}?`, message: title, confirmLabel: 'Merge' });
  if (sure && await merging.run({ folder: props.folder, number, head, way })) emit('merged');
}
</script>

<template>
  <button type="button" class="btn quiet" :title="WAYS[pull.merge].does" :disabled="merging.busy()" @click="merge">{{ LABEL[pull.merge] }}</button>
</template>
