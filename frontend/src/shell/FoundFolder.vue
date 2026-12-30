<script setup lang="ts">
// The repository in which the person started the server, with what a press on its button does:
// it becomes a workspace, and where there is code and a model, an agent begins to look through it.
import { computed } from 'vue';
import type { StartedIn } from '../api/types.gen';
import { basename } from '../lib/paths';
import { shortPath } from '../lib/workspaceName';
import { someReady } from '../models/models';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import { useOpenFolder } from './openFolder';
import { t } from '../i18n';

const props = defineProps<{ found: StartedIn }>();
const config = useConfigStore();
const openFolder = useOpenFolder();

const name = computed(() => basename(props.found.folder));
const looks = computed(() => props.found.code && !!config.server && someReady(config.server));
const opening = useAction(() => openFolder(props.found.folder, { look: looks.value }), { failed: t('The folder was not opened.'), inline: true });
</script>

<template>
  <section class="found" :aria-label="name">
    <MarkTile :name="name" :size="32" />
    <div class="found__what">
      <h2>{{ name }}</h2>
      <p class="found__where">
        <span class="path-line" :title="found.folder">{{ shortPath(found.folder) }}</span>
        <span v-if="found.branch" class="found__branch" :title="t('Branch {0}', found.branch)"><AppIcon name="branch" :size="12" /><span>{{ found.branch }}</span></span>
      </p>
    </div>
    <button type="button" class="btn lg" :aria-label="t('Open {0}', name)" :disabled="opening.busy()" @click="opening.run()">Open</button>
    <p class="found__next">
      <span v-if="opening.error.value" class="found__wrong" role="alert">{{ opening.error.value }}</span>
      <template v-else-if="looks">An agent looks through it and proposes three tasks.</template>
    </p>
  </section>
</template>

<style scoped>
.found {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px 12px;
}
.found h2 {
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-lg);
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.found__where {
  display: flex;
  gap: 12px;
  margin: 2px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.found__branch {
  display: inline-flex;
  flex: 0 1 auto;
  align-items: center;
  gap: 4px;
  min-width: 48px;
}
.found__branch > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The settings say whether an agent can look, and can arrive after the page: it has its room before. */
.found__next {
  grid-column: 2 / -1;
  min-height: 1.45em;
  margin: 0;
  color: var(--ink-2);
  line-height: 1.45;
}
.found__wrong {
  color: var(--err-ink);
}
@media (max-width: 860px) {
  .found > .btn,
  .found > .found__next {
    grid-column: 1 / -1;
  }
}
</style>
