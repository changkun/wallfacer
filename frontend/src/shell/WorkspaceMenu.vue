<script setup lang="ts">
// The workspace at the top of the rail, with the state of the connection, and
// the list to change to another one, set one up or add one.
import { computed, ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useAction } from '../ui/action';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import type { ConnState } from '../lib/useSse';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';

const props = defineProps<{ collapsed: boolean; connState: ConnState }>();

const config = useConfigStore();
const tasks = useTaskStore();
const ui = useUiStore();
const workspaces = useWorkspacesStore();

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });

// Another window may have added, renamed or deleted one.
watch(open, (on) => { if (on) void workspaces.list(); });
watch(() => workspaces.activeId, (id) => { if (id && !workspaces.workspaces.some((w) => w.id === id)) void workspaces.list(); });

const name = computed(() => workspaces.activeName || 'No workspace');
const initial = computed(() => [...name.value][0]?.toUpperCase());
const connection = computed(() =>
  ({ ok: 'Connected', reconnecting: 'Connecting…', closed: 'Not connected' })[props.connState]);

/** The tasks at work and waiting in a workspace, also in one that is not on screen. */
function activity(id: string): string {
  const { counts } = tasks;
  const key = config.server?.workspace_groups?.find((g) => g.id === id)?.key;
  const elsewhere = config.server?.active_groups?.find((g) => g.key === key);
  const running = workspaces.isActive(id) ? counts.running : elsewhere?.in_progress ?? 0;
  const waiting = workspaces.isActive(id) ? counts.waiting + counts.failed : elsewhere?.waiting ?? 0;
  return [running && `${running} running`, waiting && `${waiting} waiting`].filter(Boolean).join(', ');
}

const activation = useAction((id: string) => workspaces.activate(id), { failed: 'The workspace was not opened.' });
async function pick(id: string, folders: string[]) {
  close();
  if (folders.length === 0) ui.editWorkspaceId = id;
  else if (!workspaces.isActive(id)) await activation.run(id);
}
function edit(id: string) {
  close();
  ui.editWorkspaceId = id;
}
function add() {
  close();
  ui.showNewWorkspace = true;
}
</script>

<template>
  <button
    ref="button" type="button" class="workspace-button" :class="{ 'workspace-button--fold': collapsed }"
    :title="`${name} · ${connection}`" :aria-label="`Workspace: ${name}. ${connection}.`"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <span class="workspace-initial" aria-hidden="true">{{ initial }}</span>
    <span v-if="!collapsed" class="workspace-name">{{ name }}</span>
    <span class="workspace-conn" :class="`workspace-conn--${connState}`" :data-conn="connState" />
    <AppIcon v-if="!collapsed" name="chevron-down" :size="12" />
  </button>

  <Teleport to="body">
    <div v-if="open" ref="panel" class="workspace-panel pop" role="dialog" aria-label="Workspaces" :style="style">
      <p v-if="workspaces.error" class="workspace-problem" role="alert">
        The workspaces could not be loaded. {{ workspaces.error }}
        <button type="button" class="btn sm ghost" :disabled="workspaces.loading" @click="workspaces.list()">Try again</button>
      </p>
      <ul>
        <li v-for="w in workspaces.workspaces" :key="w.id" class="workspace-row">
          <button
            type="button" class="workspace-pick" :aria-current="workspaces.isActive(w.id) || undefined"
            :title="w.folders.join('\n')" @click="pick(w.id, w.folders)"
          >
            <AppIcon name="check" :size="14" :class="{ 'workspace-unchecked': !workspaces.isActive(w.id) }" />
            <span class="workspace-pick-name">{{ workspaces.nameOf(w.id) }}</span>
            <span class="workspace-note">{{ w.folders.length ? activity(w.id) : 'needs a folder' }}</span>
          </button>
          <button
            type="button" class="icon-btn sm" title="Settings of this workspace"
            :aria-label="`Settings of ${workspaces.nameOf(w.id)}`" @click="edit(w.id)"
          ><AppIcon name="settings" :size="14" /></button>
        </li>
      </ul>
      <button type="button" class="workspace-pick workspace-add" @click="add">
        <AppIcon name="add" :size="14" /> New workspace
      </button>
    </div>
  </Teleport>
</template>

<style scoped>
.workspace-button {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 34px;
  padding: 0 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-row);
  background: var(--bg-card);
  box-shadow: var(--sh-card);
  color: var(--ink);
  font: inherit;
  font-weight: 500;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--dur-hover);
}
.workspace-button:hover {
  border-color: var(--rule-2);
}
.workspace-button > svg {
  color: var(--ink-3);
}
.workspace-button--fold {
  justify-content: center;
  padding: 0;
}
.workspace-initial {
  display: grid;
  place-items: center;
  flex: none;
  width: 18px;
  height: 18px;
  border-radius: var(--r-xs);
  background: var(--accent);
  color: var(--accent-fg);
  font: 700 11px/1 var(--font-sans);
}
.workspace-name,
.workspace-pick-name {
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
  animation: om-pulse-soft 1.2s ease-in-out infinite;
}
.workspace-button--fold .workspace-conn {
  position: absolute;
  top: 5px;
  right: 5px;
}

.workspace-panel {
  z-index: var(--z-layer);
  width: 300px;
  padding: 4px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.workspace-panel ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.workspace-row {
  display: flex;
  align-items: center;
  gap: 2px;
}
.workspace-pick {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  min-height: 32px;
  padding: 4px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.workspace-pick:hover,
.workspace-pick:focus-visible {
  background: var(--bg-sunk);
}
.workspace-pick > svg {
  color: var(--accent-ink);
}
.workspace-unchecked {
  visibility: hidden;
}
.workspace-problem {
  margin: 0;
  padding: 6px 8px;
  font-size: 12px;
  color: var(--err-ink);
}
.workspace-note {
  flex: none;
  font-size: var(--fs-10);
  color: var(--ink-3);
}
.workspace-add {
  width: 100%;
  margin-top: 4px;
  border-top: 1px solid var(--rule);
  border-radius: 0 0 var(--r-sm) var(--r-sm);
}
</style>
