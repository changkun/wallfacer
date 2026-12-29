<script setup lang="ts">
// An open drawing: what the bar has for it, the canvas, and the shapes to put into it. A failed
// save has its reason above the canvas.
import { computed, onMounted, ref } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSubject, useSubjectStore } from '../chat/subject';
import { onReturn, useConnection } from '../lib/connection';
import { instant, plural } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import LoadingLines from '../ui/LoadingLines.vue';
import { useShortcuts } from '../ui/shortcuts';
import { useDrawing } from './drawing';
import DrawingBar from './DrawingBar.vue';
import { addressOf, deleteDrawing, type Drawing } from './drawings';
import { beginning, giveDrawing, type Request } from './requests';
import ShapesPanel from './ShapesPanel.vue';

const props = defineProps<{ drawing: Drawing; drawings: Drawing[] }>();
const emit = defineEmits<{ open: [id: string]; create: []; file: [File]; renamed: []; deleted: [] }>();

const connection = useConnection();
const host = ref<HTMLElement | null>(null);
const subject = useSubjectStore();
useSubject(() => (phase.value === 'loading' || counts.value.all ? {
  kind: 'drawing', id: props.drawing.id, name: props.drawing.name, part: counts.value.selected ? `${plural(counts.value.selected, 'shape')} of it` : undefined,
  async give() {
    // Without a wait once it is there, as the page may be about to go.
    if (phase.value === 'loading') await opening;
    if (!canvas.value) throw new Error('The drawing could not be loaded.');
    return { files: counts.value.all ? await giveDrawing(props.drawing.name, canvas.value) : [] };
  },
} : null));
const { phase, problem, state, savedAt, canvas, open, save, forget } = useDrawing(host, addressOf(props.drawing.id));
let opening: Promise<void> | undefined;
onMounted(() => { opening = open(); });
onReturn(() => { if (phase.value === 'failed') void open(); });
useShortcuts({ saveDrawing: () => { void save(); } });

const counts = computed(() => canvas.value?.counts.value ?? { all: 0, selected: 0 });
const lastSaved = computed(() => savedAt.value || instant(props.drawing.changed) || 0);

const SHAPES = 'wallfacer-whiteboard-shapes';
const shapes = ref(getStored(SHAPES) === 'true');
function showShapes(on: boolean) {
  shapes.value = on;
  setStored(SHAPES, String(on));
}

const chat = useChatWindowStore();
function ask(what: Request) {
  subject.attach();
  chat.begin({ text: beginning(what, props.drawing.name) });
}

function download() {
  const address = URL.createObjectURL(new Blob([canvas.value!.text()], { type: 'application/json' }));
  const link = Object.assign(document.createElement('a'), { href: address, download: `${props.drawing.name}.excalidraw` });
  link.click();
  URL.revokeObjectURL(address);
}

const dialog = useDialogStore();
const deleting = useAction(async () => {
  await deleteDrawing(props.drawing.id);
  forget();
  emit('deleted');
}, { failed: 'The drawing was not deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: 'Delete this drawing?', message: `“${props.drawing.name}” is deleted with everything in it. This cannot be undone.`, confirmLabel: 'Delete the drawing', danger: true,
  });
  if (sure) void deleting.run();
}
</script>

<template>
  <div class="whiteboard">
    <DrawingBar
      :drawing="drawing" :drawings="drawings" :state="phase === 'ready' ? state : ''" :saved-at="lastSaved" :empty="!counts.all" :selected="counts.selected"
      :shapes="shapes" @open="(id) => emit('open', id)" @create="emit('create')" @file="(file) => emit('file', file)" @renamed="emit('renamed')"
      @save="download" @delete="remove" @shapes="showShapes(!shapes)" @ask="ask"
    />
    <div v-if="phase === 'ready' && problem" class="whiteboard__problem" role="alert">
      <AppIcon name="alert" />
      <p>The drawing was not saved. {{ problem }} What you drew is kept in this browser.</p>
      <button type="button" class="btn quiet" :disabled="state === 'saving'" @click="save()">Try again</button>
    </div>
    <div class="whiteboard__place">
      <div class="whiteboard__sheet">
        <div ref="host" class="whiteboard__canvas" />
        <LoadingLines v-if="phase === 'loading'" class="whiteboard__loading" />
        <p v-else-if="phase === 'failed' && connection.offline" class="whiteboard__state">The drawing could not be loaded.</p>
        <div v-else-if="phase === 'failed'" class="whiteboard__state" role="alert">
          <p>The drawing could not be loaded. {{ problem }}</p>
          <button type="button" class="btn quiet" @click="open()">Try again</button>
        </div>
      </div>
      <ShapesPanel v-if="shapes && canvas" :canvas="canvas" @close="showShapes(false)" />
    </div>
  </div>
</template>

<style scoped>
.whiteboard {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.whiteboard__problem {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  border-bottom: 1px solid var(--rule);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
.whiteboard__problem > svg {
  color: var(--err);
}
.whiteboard__problem > p {
  flex: 1 1 240px;
  margin: 0;
}
.whiteboard__place {
  position: relative;
  flex: 1;
  display: flex;
  min-height: 0;
}
.whiteboard__sheet {
  position: relative;
  flex: 1;
  min-width: 0;
}
/* Over the canvas, which is empty until then. */
.whiteboard__loading {
  position: absolute;
  inset: 0;
  padding: 24px;
  background: var(--bg);
}
/* Excalidraw needs a place with a size of its own. */
.whiteboard__canvas {
  position: absolute;
  inset: 0;
}
.whiteboard__state {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  margin: 0;
  padding: 24px;
  background: var(--bg);
  color: var(--ink-3);
  text-align: center;
}
.whiteboard__state > p {
  max-width: 50ch;
  margin: 0;
}
</style>

<style src="./excalidraw.css"></style>
