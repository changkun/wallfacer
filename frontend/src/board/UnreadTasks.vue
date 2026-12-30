<script setup lang="ts">
// Says over the board which tasks are missing from it, because the server cannot read them.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { count } from '../lib/format';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';

const workspace = useOpenWorkspaceStore();
const folders = computed(() => workspace.state?.unread_tasks ?? []);
</script>

<template>
  <div v-if="folders.length" class="unread-tasks">
    <section class="unread-tasks__box" aria-label="Tasks that cannot be read">
      <p><AppIcon name="warning" :size="14" /><span v-if="folders.length === 1"><strong>1 task cannot be read</strong>. See the server log, or restore it from a <RouterLink class="link" to="/settings?tab=backup">backup</RouterLink>.</span><span v-else><strong>{{ count(folders.length) }} tasks cannot be read</strong>. See the server log, or restore them from a <RouterLink class="link" to="/settings?tab=backup">backup</RouterLink>.</span></p>
      <ul>
        <li v-for="folder in folders" :key="folder"><code>{{ folder }}</code><CopyButton :text="folder" label="Copy path" /></li>
      </ul>
    </section>
  </div>
</template>

<style scoped>
.unread-tasks {
  flex: none;
  padding: var(--sp-4) var(--sp-5) 0;
}
.unread-tasks__box {
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-neutral);
}
.unread-tasks p {
  display: flex;
  gap: 10px;
  margin: 0;
  line-height: 1.45;
}
.unread-tasks p > svg {
  flex: none;
  margin-top: 3px;
  color: var(--warn);
}
.unread-tasks ul {
  max-height: 84px;
  margin: 2px 0 0;
  padding: 0 0 0 24px;
  overflow-y: auto;
  list-style: none;
}
.unread-tasks li {
  display: flex;
  align-items: center;
  gap: 6px;
}
.unread-tasks code {
  min-width: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
</style>
