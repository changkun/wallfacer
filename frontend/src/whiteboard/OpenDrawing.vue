<script setup lang="ts">
// An open drawing: what the bar has for it, the canvas, and the shapes to put into it. A failed
// save has its reason above the canvas. On a phone the drawing is there to look at, with a line
// to an agent below it, and gets its tools when the person asks for them.
import { computed, onMounted, ref, shallowRef, watch } from 'vue';
import AskField from '../chat/AskField.vue';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSubject, useSubjectStore } from '../chat/subject';
import { t, tn } from '../i18n';
import { onReturn, useConnection } from '../lib/connection';
import { download } from '../lib/download';
import { instant } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { PHONE, useMedia } from '../lib/useSize';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import LoadingLines from '../ui/LoadingLines.vue';
import { useShortcuts } from '../ui/shortcuts';
import { useDrawing } from './drawing';
import DrawingBar, { type Act } from './DrawingBar.vue';
import { addressOf, deleteDrawing, type Drawing } from './drawings';
import GroundDialog from './GroundDialog.vue';
import { beginning, giveDrawing, REQUESTS, toDraw, type Request } from './requests';
import ShapesPanel from './ShapesPanel.vue';

const props = defineProps<{ drawing: Drawing; drawings: Drawing[] }>();
const emit = defineEmits<{ open: [id: string]; create: []; file: [File]; renamed: []; deleted: []; beside: [Drawing]; answered: [] }>();

const connection = useConnection();
const host = ref<HTMLElement | null>(null);
const subject = useSubjectStore();
/** The shapes that the chat is asked about, when that is not the whole drawing. */
const only = shallowRef<string[]>();
useSubject(() => {
  if (phase.value !== 'loading' && !counts.value.all) return null;
  const shapes = only.value;
  return {
    kind: 'drawing', id: props.drawing.id, name: props.drawing.name, part: shapes && tn(shapes.length, '{0} shape of it', '{0} shapes of it'),
    async give() {
      // Without a wait once it is there, as the page may be about to go.
      if (phase.value === 'loading') await opening;
      if (!canvas.value) throw new Error(t('The drawing could not be loaded.'));
      return { files: counts.value.all ? await giveDrawing(props.drawing.name, canvas.value, shapes) : [] };
    },
  };
});
watch(() => subject.attached, (now) => { if (!now) only.value = undefined; });
const { phase, problem, state, savedAt, canvas, open, save, forget, takeAnswer } = useDrawing(host, addressOf(props.drawing.id), (made) => { emit('beside', made); });
let opening: Promise<void> | undefined;
onMounted(() => { opening = open(); });
onReturn(() => { if (phase.value === 'failed') void open(); });
useShortcuts({ saveDrawing: () => { void save(); } });

const counts = computed(() => canvas.value?.counts.value ?? { all: 0, selected: 0 });
const lastSaved = computed(() => savedAt.value || instant(props.drawing.changed) || 0);

const phone = useMedia(PHONE);
const editing = ref(false);
const looking = computed(() => phone.value && !editing.value);
watch([canvas, looking], ([to, on]) => to?.look(on), { flush: 'sync' });

const SHAPES = 'wallfacer-whiteboard-shapes';
const shapes = ref(getStored(SHAPES) === 'true');
function showShapes(on: boolean) {
  shapes.value = on;
  setStored(SHAPES, String(on));
  if (on) editing.value = true;
}

// An agent may have changed the drawing.
const chats = useChatStore();
watch(() => chats.running, (_, before) => {
  if (!before) return;
  takeAnswer();
  emit('answered');
});

const chat = useChatWindowStore();
function ask(what: Request, selection: boolean) {
  only.value = selection ? canvas.value?.selected() : undefined;
  subject.attach();
  chat.begin({ text: beginning(what, props.drawing.name, selection) });
}

function saveFile() {
  const address = URL.createObjectURL(new Blob([canvas.value!.text()], { type: 'application/json' }));
  download(address, `${props.drawing.name}.excalidraw`);
  URL.revokeObjectURL(address);
}

const dialog = useDialogStore();
const deleting = useAction(async () => {
  await deleteDrawing(props.drawing.id);
  forget();
  emit('deleted');
}, { failed: t('The drawing was not deleted.') });
async function remove() {
  const sure = await dialog.confirm({
    title: t('Delete drawing?'), message: t('“{0}” will be permanently deleted.', props.drawing.name), confirmLabel: t('Delete'), danger: true,
  });
  if (sure) void deleting.run();
}
async function clear() {
  if (await dialog.confirm({ title: t('Clear drawing?'), message: t('Everything on “{0}” will be removed.', props.drawing.name), confirmLabel: t('Clear', { as: 'drawing' }), danger: true })) canvas.value?.clear();
}

const choosesGround = ref(false);
function act(what: Act) {
  if (what === 'shapes') showShapes(!shapes.value || looking.value);
  else if (what === 'background') choosesGround.value = true;
  else if (what === 'find') canvas.value?.find();
  else if (what === 'shortcuts') canvas.value?.showKeys();
  else if (what === 'picture') canvas.value?.savePicture();
  else if (what === 'download') saveFile();
  else if (what === 'clear') void clear();
  else void remove();
}
</script>

<template>
  <div class="whiteboard own-ground">
    <DrawingBar
      :drawing="drawing" :drawings="drawings" :state="phase === 'ready' ? state : ''" :saved-at="lastSaved" :saved-here="savedAt > 0" :empty="!counts.all" :selected="counts.selected"
      :shapes="shapes && !looking" :editing="phone ? editing : undefined"
      @open="(id) => emit('open', id)" @create="emit('create')" @file="(file) => emit('file', file)" @renamed="emit('renamed')"
      @act="act" @ask="ask" @edit="editing = $event"
    />
    <div v-if="phase === 'ready' && problem" class="whiteboard__problem" role="alert">
      <p><AppIcon name="alert" /> The drawing was not saved. {{ problem }} Your changes are kept in this browser.</p>
      <button type="button" class="btn quiet" :disabled="state === 'saving'" @click="save()">Retry</button>
    </div>
    <div class="whiteboard__place" :class="{ 'whiteboard__place--looking': looking }">
      <div class="whiteboard__sheet">
        <div ref="host" class="whiteboard__canvas" />
        <LoadingLines v-if="phase === 'loading'" class="whiteboard__loading" />
        <p v-else-if="phase === 'ready' && looking && !counts.all" class="whiteboard__state">Nothing drawn yet.</p>
        <p v-else-if="phase === 'failed' && connection.offline" class="whiteboard__state">The drawing could not be loaded.</p>
        <div v-else-if="phase === 'failed'" class="whiteboard__state" role="alert">
          <p>The drawing could not be loaded. {{ problem }}</p>
          <button type="button" class="btn quiet" @click="open()">Retry</button>
        </div>
      </div>
      <ShapesPanel v-if="shapes && canvas && !looking" :canvas="canvas" @close="showShapes(false)" />
    </div>
    <div v-if="looking && canvas" class="whiteboard__ground" :class="{ 'whiteboard__ground--dark': canvas.dark.value }" :style="{ background: canvas.ground.value }" />
    <AskField v-if="looking && phase === 'ready'" :label="counts.all ? t('Change the drawing') : t('Describe a drawing')" :also="toDraw(drawing.name, !counts.all)">
      <template #rest>
        <button v-for="r in REQUESTS" :key="r.id" type="button" class="btn quiet" :title="r.tooltip" :disabled="!counts.all" @click="ask(r.id, false)">{{ r.label }}</button>
      </template>
    </AskField>
    <GroundDialog v-if="canvas" :open="choosesGround" :color="canvas.ground.value" :dark="canvas.dark.value" @choose="canvas.paint" @close="choosesGround = false" />
  </div>
</template>

<style scoped>
.whiteboard {
  position: relative;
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
.whiteboard__problem svg {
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
/* The line to the agent is over the foot of the page, and the whole drawing above it. */
.whiteboard__place--looking {
  margin-bottom: var(--foot-room);
}
/* The ground of the drawing goes on under that line. In the dark, Excalidraw turns all colors. */
.whiteboard__ground {
  position: absolute;
  inset: auto 0 0;
  height: var(--foot-room);
}
.whiteboard__ground--dark {
  filter: invert(93%) hue-rotate(180deg);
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
