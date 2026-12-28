<script setup lang="ts">
// Says over the board which tasks are missing from it, because the server cannot read them.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { plural } from '../lib/format';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';

const workspace = useOpenWorkspaceStore();
const folders = computed(() => workspace.state?.unread_tasks ?? []);
</script>

<template>
  <div v-if="folders.length" class="unread-tasks">
    <section class="unread-tasks__box" aria-label="Tasks that cannot be read">
      <p><AppIcon name="warning" :size="14" /><span><strong>{{ plural(folders.length, 'task') }} cannot be read</strong> and {{ folders.length === 1 ? 'is' : 'are' }} missing here. The log of the server says why. A <RouterLink class="link" to="/settings?tab=backup">backup</RouterLink> may have {{ folders.length === 1 ? 'it' : 'them' }}.</span></p>
      <ul>
        <li v-for="folder in folders" :key="folder"><code>{{ folder }}</code><CopyButton :text="folder" label="Copy the folder" /></li>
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
  background: var(--bg-sunk);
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
