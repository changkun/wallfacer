<script setup lang="ts">
// The terminal of one workspace, a panel that can be docked at any edge.
// DockWorkspace mounts it once and names the element it is shown in; Teleport moves it there, so the
// screen and the shells go on. xterm must keep its DOM renderer: one that draws
// on a canvas loses its content when it is moved.
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { Terminal } from '@xterm/xterm';
import type { FitAddon } from '@xterm/addon-fit';
import { folderNames } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { t } from '../i18n';
import { hint } from '../ui/shortcuts';
import { useTerminalConnection } from './connection';
import { useDockStore } from './dock';
import { DOCK_DRAG_KEY } from './drag';
import { terminalTheme } from './theme';
import type { DockRegion } from './types';

const props = defineProps<{
  target: HTMLElement | null;
  /** Whether the tab shows the workspace. The shells go on when it does not. */
  here: boolean;
}>();

const EDGES: { edge: DockRegion; label: string }[] = [
  { edge: 'left', label: t('Dock at the left') }, { edge: 'bottom', label: t('Dock at the bottom') }, { edge: 'top', label: t('Dock at the top') }, { edge: 'right', label: t('Dock at the right') },
];
const KILL_LINE = '\x15';
const KILL_TO_END = '\x0b';

const dock = useDockStore();
const open = computed(() => props.here && dock.isOpen('terminal'));
const maximized = computed(() => dock.maximized === 'terminal');
const region = computed(() => dock.regionOf('terminal'));

const workspace = useOpenWorkspaceStore();
/** What to call each folder, when there are several to choose from. */
const folders = computed(() => (workspace.folders.length > 1 ? folderNames(workspace.folders) : new Map<string, string>()));
const places = computed(() => [...folders.value].map(([id, label]) => ({ id, label })));

const container = ref<HTMLElement | null>(null);
let term: Terminal | undefined;
let fitter: FitAddon | undefined;
const watchers: { disconnect: () => void }[] = [];

const shells = useTerminalConnection({
  size: () => ({ cols: term?.cols ?? 80, rows: term?.rows ?? 24 }),
  write: (data) => term?.write(data),
  // The last line stays on clear(); this empties the screen too.
  clear: () => { term?.clear(); term?.write('\x1b[2J\x1b[H'); },
  focus: () => term?.focus(),
  // Such a console draws its lines again after a new size, and xterm must not do it too.
  onWindows: (buildNumber) => { if (term) term.options.windowsPty = { backend: 'conpty', buildNumber }; },
}, () => { if (props.here) dock.closeTerminal(); });

function fit() {
  // A hidden panel has no size to fit.
  if (open.value && container.value?.offsetWidth) fitter?.fit();
}

async function start() {
  const [{ Terminal }, { FitAddon }] = await Promise.all([
    import('@xterm/xterm'), import('@xterm/addon-fit'), import('@xterm/xterm/css/xterm.css'),
  ]);
  if (term || !container.value) return;
  term = new Terminal({
    cursorBlink: true,
    fontSize: 12,
    fontFamily: 'ui-monospace, "SF Mono", Menlo, Monaco, "Courier New", monospace',
    theme: terminalTheme(),
    macOptionIsMeta: true,
  });
  fitter = new FitAddon();
  term.loadAddon(fitter);
  term.open(container.value);
  term.onData(shells.input);
  term.onResize(shells.resize);
  term.attachCustomKeyEventHandler((e) => {
    const line = e.metaKey ? { Backspace: KILL_LINE, k: KILL_TO_END }[e.key] : undefined;
    if (!line) return true;
    e.preventDefault();
    if (e.type === 'keydown') shells.input(line);
    return false;
  });

  const size = new ResizeObserver(fit);
  size.observe(container.value);
  const theme = new MutationObserver(() => { if (term) term.options.theme = terminalTheme(); });
  theme.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-palette'] });
  watchers.push(size, theme);
}

async function show(focus: boolean) {
  await nextTick();
  if (!term) await start();
  else if (!shells.connected()) term.reset();
  fit();
  shells.connect(focus);
  if (focus) term?.focus();
}
// Who goes to another workspace has not asked for the terminal.
watch([open, () => props.here], ([on], [, wasHere]) => { if (on) void show(wasHere); });
watch(() => props.target, async () => {
  await nextTick();
  fit();
  if (open.value) term?.focus();
});
onMounted(() => { if (open.value) void show(true); });
onBeforeUnmount(() => {
  for (const w of watchers) w.disconnect();
  shells.disconnect();
  term?.dispose();
});

const drag = inject(DOCK_DRAG_KEY, null);
function onBarDown(e: PointerEvent) {
  if (!(e.target as HTMLElement).closest('button')) drag?.begin('terminal', e);
}
</script>

<template>
  <Teleport :to="props.target" :disabled="!props.target">
    <section v-show="open" class="dock-panel terminal-panel" aria-label="Terminal">
      <div class="terminal-tab-bar dock-panel__grip" @pointerdown="onBarDown">
        <div class="terminal-tabs">
          <div v-for="tab in shells.tabs.value" :key="tab.id" class="terminal-tab" :class="{ 'terminal-tab--active': tab.active }">
            <button type="button" class="terminal-tab__name" :aria-pressed="tab.active" @click="shells.select(tab.id)">{{ tab.label }}<span v-if="folders.has(tab.cwd)" class="terminal-tab__folder">{{ folders.get(tab.cwd) }}</span></button>
            <button type="button" class="reach terminal-tab__close" :title="t('End {0}', tab.label)" :aria-label="t('End {0}', tab.label)" @click="shells.close(tab.id)">
              <AppIcon name="close" :size="11" />
            </button>
          </div>
          <AppMenu v-if="places.length" :items="places" label="New shell" icon="add" align="start" button-class="icon-btn sm" @select="shells.add" />
          <button v-else type="button" class="icon-btn sm" title="New shell" aria-label="New shell" @click="shells.add()"><AppIcon name="add" :size="13" /></button>
        </div>
        <div class="dock-panel__controls">
          <button
            v-for="{ edge, label } in EDGES" :key="edge" type="button" class="icon-btn sm" :class="{ on: region === edge && !maximized }"
            :aria-pressed="region === edge && !maximized" :title="label" :aria-label="label" @click="dock.dockTo('terminal', edge)"
          ><AppIcon :name="`dock-${edge}`" :size="14" /></button>
          <button
            type="button" class="icon-btn sm" :class="{ on: maximized }" :aria-pressed="maximized"
            :title="maximized ? t('Smaller') : t('Fill the page')" :aria-label="maximized ? t('Smaller') : t('Fill the page')" @click="dock.toggleMaximize('terminal')"
          ><AppIcon name="window" :size="14" /></button>
          <button type="button" class="icon-btn sm" :title="t('Close ({0})', hint('terminal'))" aria-label="Close the terminal" @click="dock.closeTerminal()">
            <AppIcon name="close" :size="14" />
          </button>
        </div>
      </div>
      <div ref="container" class="terminal-screen" />
    </section>
  </Teleport>
</template>
