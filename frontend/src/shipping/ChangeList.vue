<script setup lang="ts">
// What came with a release, or what no release has yet: the newest first, a few of them until
// the person wants more, so that what stands below the list is seen as well.
import { computed, ref, watch } from 'vue';
import type { RecordOnly, ShippingChanges } from '../api/types.gen';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import ChangeRows from './ChangeRows.vue';

const props = withDefaults(defineProps<{
  folder: string; /** The page of the repository on the host, or ''. */ url: string;
  /** The tag of a release. */ release?: string;
  only: RecordOnly | '';
  /** The newest ones, where the page has them. */ known?: ShippingChanges;
  /** For how many there is room until they are here. */ lines?: number;
}>(), { release: '', known: undefined, lines: 4 });

const AT_FIRST = 8;
const AT_ONCE = 30;
const read = (from: string, signal?: AbortSignal) => call('GET /shipping/changes', { query: { folder: props.folder, release: props.release, from, only: props.only }, signal });
const first = useResource(
  (signal) => (props.known && !props.only ? Promise.resolve(props.known) : read('', signal)),
  { forgetOn: [() => props.folder, () => props.release, () => props.only], reloadOn: [() => props.known] },
);

const rest = ref<ShippingChanges[]>([]);
const asMany = ref(AT_FIRST);
watch(() => [props.folder, props.release, props.only], () => { asMany.value = AT_FIRST; });
watch(() => first.data.value?.changes[0]?.commit, () => { rest.value = []; });
const all = computed(() => [...first.data.value?.changes ?? [], ...rest.value.flatMap((r) => r.changes)]);
const next = computed(() => (rest.value.at(-1) ?? first.data.value)?.next ?? '');

const loading = useAction(async () => {
  const from = next.value;
  const part = await read(from);
  if (next.value === from) rest.value = [...rest.value, part]; // nothing came onto the branch meanwhile
}, { failed: t('The changes could not be loaded.') });
async function showMore() {
  if (asMany.value + AT_ONCE > all.value.length && next.value) await loading.run();
  asMany.value += AT_ONCE;
}
</script>

<template>
  <LoadState :of="first" failed="The changes could not be loaded." :lines="lines">
    <ul v-if="all.length" class="changes"><ChangeRows :changes="all.slice(0, asMany)" :folder="folder" :url="url" /></ul>
    <p v-else class="changes__none">{{ next ? t('None among the newest') : t('None') }}</p>
    <button v-if="next || all.length > asMany" type="button" class="btn quiet at-edge" :disabled="loading.busy()" @click="showMore">More</button>
  </LoadState>
</template>

<style scoped>
.changes {
  margin: 0;
  padding: 0;
  list-style: none;
}
.changes__none {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
  line-height: var(--h-control);
}
</style>
