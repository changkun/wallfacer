<script setup lang="ts">
// Dockable panel workspace shell. Wraps the RouterView page (the fixed center
// "editor") and lays dockable panels around the four edges, each in a
// resizable region. A maximized panel eclipses everything via an absolute
// overlay. The live panel (terminal) is mounted once here for each workspace and
// teleported into its current region's mount point so its xterm + WebSocket
// survive moves.
import { ref, computed, reactive, provide, watch } from 'vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import TerminalPanel from './TerminalPanel.vue';
import { useDockStore } from './dock';
import { clampRegionSize } from './layout';
import { DOCK_DRAG_KEY, hitTestZone } from './drag';
import { REGION_MIN_SIZE, type DockRegion, type PanelId } from './types';
import { panelRoom } from '../ui/asidePane';
import { useFootPlace } from '../ui/foot';
import FootPlace from '../ui/FootPlace.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import { useEdge, usePull, type Edge } from '../ui/pull';

const { foot, room } = useFootPlace();
const dock = useDockStore();
const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const wsEl = ref<HTMLElement | null>(null);

// Mount points the panels teleport into. Each edge has one; `maxEl` hosts a
// maximized panel. v-show (not v-if) keeps maxEl in the DOM so its ref is stable.
const topEl = ref<HTMLElement | null>(null);
const leftEl = ref<HTMLElement | null>(null);
const rightEl = ref<HTMLElement | null>(null);
const bottomEl = ref<HTMLElement | null>(null);
const maxEl = ref<HTMLElement | null>(null);
const regionEl: Record<DockRegion, typeof topEl> = {
  top: topEl, left: leftEl, right: rightEl, bottom: bottomEl,
};

// The panels are about a workspace. They come back when there is one.
function occupied(region: DockRegion): boolean {
  return workspace.id !== '' && dock.layout.regions[region] != null;
}
const maximized = computed(() => workspace.id !== '' && dock.maximized != null);

// The workspaces that the tab has shown. Their shells go on until they are ended
// or the workspace is deleted.
const visited = ref<string[]>([]);
watch(() => workspace.id, (id) => { if (id && !visited.value.includes(id)) visited.value.push(id); }, { immediate: true });
watch(() => workspaces.workspaces, (all) => {
  visited.value = visited.value.filter((id) => id === workspace.id || all.some((w) => w.id === id));
});

// While an edge is pulled, its size is only here. The store writes each one that
// it is given into the browser's storage, and gets the last.
const live = reactive<Record<DockRegion, number | null>>({
  top: null, left: null, right: null, bottom: null,
});
function edgeOf(region: DockRegion) {
  return useEdge({
    size: computed(() => live[region] ?? dock.sizeOf(region)),
    least: REGION_MIN_SIZE,
    most: () => dock.regionMax(region),
    upright: region === 'left' || region === 'right',
    after: region === 'right' || region === 'bottom',
    resize: (to) => { live[region] = clampRegionSize(to, dock.regionMax(region)); },
    done: () => {
      if (live[region] != null) dock.resize(region, live[region]);
      live[region] = null;
    },
  });
}
const edges: Record<DockRegion, Edge> = { top: edgeOf('top'), left: edgeOf('left'), right: edgeOf('right'), bottom: edgeOf('bottom') };
function regionStyle(region: DockRegion) {
  const { size, upright } = edges[region];
  return { [upright ? 'width' : 'height']: `${size.value}px` };
}

// Which mount point the terminal should teleport into right now.
const terminalTarget = computed<HTMLElement | null>(() => {
  if (dock.maximized === 'terminal') return maxEl.value;
  const r = dock.regionOf('terminal');
  return r ? regionEl[r].value : null;
});

// --- Drag-to-dock ----------------------------------------------------------
// A panel header starts a drag; an edge drop-zone overlay shows where it will
// land. Dropping on a zone docks the panel there; dropping in the center is a
// no-op.
const drag = reactive<{ panel: PanelId | null; zone: DockRegion | null }>({ panel: null, zone: null });

const pull = usePull();
function beginDrag(panel: PanelId, start: PointerEvent) {
  pull(start, {
    move(dx, dy, { clientX, clientY }) {
      // A press that trembles is still a press.
      if (!drag.panel && Math.hypot(dx, dy) < 5) return;
      drag.panel = panel;
      drag.zone = wsEl.value && hitTestZone(wsEl.value.getBoundingClientRect(), clientX, clientY);
    },
    end(canceled) {
      const { zone } = drag;
      Object.assign(drag, { panel: null, zone: null });
      if (!zone || canceled) return;
      if (dock.maximized === panel) dock.restore();
      dock.dockTo(panel, zone);
    },
  });
}

provide(DOCK_DRAG_KEY, { begin: beginDrag });
</script>

<template>
  <div ref="wsEl" class="dock-ws" :style="room" :class="{ 'dock-ws--dragging': drag.panel }">
    <template v-if="occupied('top')">
      <div class="dock-region dock-region--top" :style="regionStyle('top')">
        <div ref="topEl" class="dock-region__mount" />
      </div>
      <PaneEdge :edge="edges.top" label="Height of the panel" />
    </template>

    <div class="dock-mid">
      <template v-if="occupied('left')">
        <div class="dock-region dock-region--left" :style="regionStyle('left')">
          <div ref="leftEl" class="dock-region__mount" />
        </div>
        <PaneEdge :edge="edges.left" label="Width of the panel" />
      </template>

      <div class="dock-editor" :style="{ '--panel-room': `${panelRoom}px` }"><slot /></div>

      <template v-if="occupied('right')">
        <PaneEdge :edge="edges.right" label="Width of the panel" />
        <div class="dock-region dock-region--right" :style="regionStyle('right')">
          <div ref="rightEl" class="dock-region__mount" />
        </div>
      </template>
    </div>

    <FootPlace :of="foot" />

    <template v-if="occupied('bottom')">
      <PaneEdge :edge="edges.bottom" label="Height of the panel" />
      <div class="dock-region dock-region--bottom" :style="regionStyle('bottom')">
        <div ref="bottomEl" class="dock-region__mount" />
      </div>
    </template>

    <!-- Drop-zone overlay shown while dragging a panel header. -->
    <div v-if="drag.panel" class="dock-drop">
      <div
        v-for="z in (['left', 'right', 'top', 'bottom'] as const)"
        :key="z"
        class="dock-drop__zone"
        :class="[`dock-drop__zone--${z}`, { 'dock-drop__zone--active': drag.zone === z }]"
      />
    </div>

    <!-- Maximized-panel overlay. Kept mounted (v-show) so its ref is stable. -->
    <div v-show="maximized" ref="maxEl" class="dock-max" />

    <!-- Persistent panel hosts: mounted once, teleport into their current slot. -->
    <TerminalPanel v-for="id in visited" :key="id" :target="terminalTarget" :here="id === workspace.id" />
  </div>
</template>
