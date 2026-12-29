<script setup lang="ts">
// The row of the settings that connects what knows the errors of the released app.
import { computed, ref } from 'vue';
import { plural } from '../lib/format';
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
      <span v-if="sources" class="row-help">{{ plural(sources, 'source') }}</span>
      <button type="button" class="btn quiet" @click="choosing = true">{{ sources ? 'Sources…' : 'Set up…' }}</button>
    </div>
  </div>
  <SourcesDialog v-if="choosing" @close="choosing = false" />
</template>
