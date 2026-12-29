<script setup lang="ts">
// What of a repository no release has yet: the pull requests on their way to the branch, and
// what is on it, the newest first.
import { computed, ref, watch } from 'vue';
import type { RecordOnly } from '../api/types.gen';
import type { State } from '../production/production';
import AboveCommits from './AboveCommits.vue';
import ChangeFilter from './ChangeFilter.vue';
import ChangeList from './ChangeList.vue';
import type { Page, Repository } from './facts';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; production?: State; repository: Repository }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const above = computed(() => onItsWay(props.page, props.production, props.repository.folder).any);
const known = computed(() => ({ changes: props.repository.waiting, next: props.repository.waiting_next }));
const only = ref<RecordOnly | ''>('');
watch(() => props.repository.folder, () => { only.value = ''; });
</script>

<template>
  <AboveCommits :page="page" :production="production" :repository="repository" @changed="$emit('changed')" @errors-changed="$emit('errorsChanged')" />
  <ShippingSection v-if="repository.waiting.length" title="Commits" :bare="!above">
    <template v-if="repository.waiting.some((c) => c.entries.length)" #tool><ChangeFilter v-model="only" /></template>
    <template #list><ChangeList :folder="repository.folder" :url="repository.url" :only="only" :known="known" /></template>
  </ShippingSection>
</template>
