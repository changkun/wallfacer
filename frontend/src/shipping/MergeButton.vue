<script setup lang="ts">
// Merges a pull request in the way that its repository allows. What reaches the
// branch reaches everybody, so the person confirms what happens at once.
import { computed } from 'vue';
import type { MergeWay, ShippingPull } from '../api/types.gen';
import { t } from '../i18n';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';

const props = defineProps<{ pull: ShippingPull & { merge: MergeWay }; folder: string; branch: string }>();
const emit = defineEmits<{ merged: [] }>();

const WAYS = computed<Record<MergeWay, { does: string; done: string }>>(() => ({
  now: { does: t('Merge #{0} into {1}', props.pull.number, props.branch), done: t('#{0} was merged', props.pull.number) },
  when_ready: { does: t('GitHub merges #{0} when its checks and reviews are complete', props.pull.number), done: t('GitHub merges #{0} when it is ready', props.pull.number) },
  queue: { does: t('Add #{0} to the merge queue', props.pull.number), done: t('#{0} is in the merge queue', props.pull.number) },
}));
const LABEL: Record<MergeWay, string> = { now: t('Merge'), when_ready: t('Auto-merge'), queue: t('Queue', { as: 'to add' }) };

const merging = useAction((body: BodyOf<'POST /shipping/merge'>) => call('POST /shipping/merge', { body }), {
  failed: t('#{0} was not merged.', props.pull.number), done: (_, body) => WAYS.value[body.way].done,
});
async function merge() {
  const { number, head, merge: way, title } = props.pull;
  const sure = way !== 'now' || await useDialogStore().confirm({ title: t('Merge #{0} into {1}?', number, props.branch), message: title, confirmLabel: t('Merge'), merges: true });
  if (sure && await merging.run({ folder: props.folder, number, head, way })) emit('merged');
}
</script>

<template>
  <button type="button" class="btn quiet merges" :title="WAYS[pull.merge].does" :disabled="merging.busy()" @click="merge">{{ LABEL[pull.merge] }}</button>
</template>
