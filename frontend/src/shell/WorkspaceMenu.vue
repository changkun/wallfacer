<script setup lang="ts">
// The workspace at the top of the rail, with the state of the connection. A
// press opens the menu of workspaces.
import { computed, ref, watch } from 'vue';
import { storeToRefs } from 'pinia';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { useConnection } from '../lib/connection';
import { useOrganizationsStore } from '../stores/organizations';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import WorkspaceInitial from './WorkspaceInitial.vue';
import WorkspaceList from './WorkspaceList.vue';

defineProps<{ collapsed: boolean }>();

const ui = useUiStore();
const workspaces = useWorkspacesStore();
// Asked now, so that the menu opens with its groups.
const organizations = useOrganizationsStore();
const link = useConnection();

const { showWorkspaces: open } = storeToRefs(ui);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });

// Another window may have added, renamed or deleted one, and the one opened last
// comes first.
watch(open, (on) => {
  if (!on) return;
  void workspaces.list();
  void organizations.here.reload();
});
watch(() => workspaces.activeId, (id, before) => {
  if (id && (before || !workspaces.workspaces.some((w) => w.id === id))) void workspaces.list();
});

const name = computed(() => workspaces.activeName || 'No workspace');
// Beside the name there is no room for where it is, or whose.
const label = computed(() => workspaces.partsOf(workspaces.activeId).label || name.value);
const shared = computed(() => !!workspaces.workspaces.find((w) => w.id === workspaces.activeId)?.team_board);
const connection = computed(() =>
  ({ ok: 'Connected', reconnecting: 'Connecting…', closed: 'Not connected' })[link.state]);
</script>

<template>
  <button
    ref="button" type="button" class="workspace-button" :class="{ 'workspace-button--fold': collapsed }"
    :title="`${name} · ${connection}`" :aria-label="`Workspace: ${name}. ${connection}.`"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <WorkspaceInitial :name="label" />
    <span v-if="!collapsed" class="workspace-name">{{ label }}</span>
    <AppIcon v-if="!collapsed && shared" name="team" :size="13" />
    <span class="workspace-conn" :class="`workspace-conn--${link.state}`" :data-conn="link.state" />
    <AppIcon v-if="!collapsed" name="chevron-down" :size="12" />
  </button>

  <Teleport to="body">
    <div v-if="open" ref="panel" class="workspace-panel pop" role="dialog" aria-label="Workspaces" :style="style">
      <WorkspaceList @close="close" />
    </div>
  </Teleport>
</template>

<style scoped>
.workspace-button {
  position: relative;
  display: flex;
  align-items: center;
  /* The square is 2px wider than the icons below, the name stands over theirs. */
  gap: 6px;
  width: 100%;
  min-height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-weight: var(--fw-medium);
  text-align: left;
  cursor: pointer;
  transition: background var(--dur-hover);
}
.workspace-button:hover,
.workspace-button[aria-expanded='true'] {
  background: var(--bg-hover);
}
.workspace-button > svg {
  color: var(--ink-3);
}
.workspace-button--fold {
  justify-content: center;
  padding: 0;
}
.workspace-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.workspace-conn {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--err);
}
.workspace-conn--ok {
  background: var(--ok);
}
.workspace-conn--reconnecting {
  background: var(--warn);
  animation: breathe 1.5s ease-in-out infinite;
}
.workspace-button--fold .workspace-conn {
  position: absolute;
  top: 5px;
  right: 5px;
}

.workspace-panel {
  z-index: var(--z-layer);
  width: 340px;
  padding: 6px;
}
</style>
