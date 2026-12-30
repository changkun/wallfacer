<script setup lang="ts">
// A web page or a picture of the workspace as a browser shows it. It stays as it is when its
// file changes, because a reload would lose the place in it.
import { computed, ref } from 'vue';
import type { PageFile } from '../api/types';
import { dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { usePagesStore } from './pages';

const props = defineProps<{ of: PageFile }>();
const pages = usePagesStore();
const now = useNow();
const shown = ref(props.of);
const isNewer = computed(() => props.of.modified !== shown.value.modified);
</script>

<template>
  <div class="page-view own-ground">
    <p v-if="isNewer" class="page-view__note" role="status">
      This file has changed {{ dateTime(of.modified, now) }}. <button type="button" class="btn quiet" @click="shown = of">Reload</button>
    </p>
    <iframe
      :key="shown.modified" :src="shown.url" :title="pages.nameOf(shown)" allow="fullscreen"
      sandbox="allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox"
    />
  </div>
</template>

<style scoped>
.page-view {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding-bottom: var(--foot-room);
}
.page-view iframe {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: none;
  /* A page without colors of its own is black on white, as in a browser. */
  color-scheme: light;
  background: Canvas;
}
.page-view__note {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 6px;
  margin: 0;
  padding: 4px 16px;
  border-bottom: 1px solid var(--rule);
  color: var(--ink-2);
  font-size: var(--fs-base);
}
</style>
