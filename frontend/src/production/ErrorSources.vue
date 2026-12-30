<script setup lang="ts">
// The row of the settings that connects what knows the errors of the released app.
import { computed, ref } from 'vue';

import { useProductionStore } from './production';
import SourcesDialog from './SourcesDialog.vue';

const { now } = useProductionStore();
const sources = computed(() => now.data.value?.sources.length ?? 0);
const choosing = ref(false);
</script>

<template>
  <div class="row">
    <div class="row-main"><span class="row-title">Errors</span></div>
    <div class="row-end">
      <span v-if="sources" class="row-help">{{ tn(sources, '{0} source', '{0} sources') }}</span>
      <button type="button" class="btn quiet" @click="choosing = true">{{ sources ? t('Sources…') : t('Set up…') }}</button>
    </div>
  </div>
  <SourcesDialog v-if="choosing" @close="choosing = false" />
</template>
