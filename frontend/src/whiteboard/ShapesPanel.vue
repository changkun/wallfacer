<script setup lang="ts">
// The shapes that are ready: a press puts one into the middle of the drawing,
// and it can be drawn to its place.
import { computed, onMounted, ref, shallowRef } from 'vue';
import { t } from '../i18n';
import { useMedia } from '../lib/useSize';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import SearchField from '../ui/SearchField.vue';
import type { Canvas } from './canvas';
import ShapePicture from './ShapePicture.vue';
import type { Group, Ready } from './stock';

const props = defineProps<{ canvas: Canvas }>();
const emit = defineEmits<{ close: [] }>();

const stock = props.canvas.stock;
const ready = shallowRef<Group[]>([]);
onMounted(async () => { ready.value = await stock.groups(); });

/** What is over the person's own. */
const CUSTOM = t('Custom');
const search = ref('');
const groups = computed(() => {
  const letters = search.value.trim().toLowerCase();
  const found = (shape: Ready) => `${shape.name} ${shape.also}`.toLowerCase().includes(letters);
  return [{ group: CUSTOM, shapes: stock.own.value }, ...ready.value]
    .map(({ group, shapes }) => ({ group, shapes: letters ? shapes.filter(found) : shapes }))
    .filter(({ shapes }) => shapes.length);
});
const isOwn = (group: string) => group === CUSTOM;

const coversDrawing = useMedia('(max-width: 720px)');
function put(shape: Ready) {
  props.canvas.put(shape);
  if (coversDrawing.value) emit('close');
}

function onDrag(e: DragEvent, shape: Ready) {
  const { type, data } = stock.dropped(shape);
  e.dataTransfer?.setData(type, data);
}

const selected = computed(() => props.canvas.counts.value.selected);
const actions = computed<MenuItem<'keep' | 'file'>[]>(() => [
  { id: 'keep', label: t('Save selection'), icon: 'add', disabled: !selected.value, hint: selected.value ? undefined : t('Select something first') },
  { id: 'file', label: t('Import…'), icon: 'file', hint: t('.excalidrawlib file') },
]);
const file = ref<HTMLInputElement | null>(null);
const keeping = useAction(() => stock.keep(props.canvas.drawn(props.canvas.selected())), { failed: t('The shape was not saved.') });
const removing = useAction((shape: Ready) => stock.remove(shape.id), { failed: t('The shape was not removed.') });
const adding = useAction((from: File) => stock.addFile(from), { failed: t('The library was not imported.') });
function act(what: 'keep' | 'file') {
  if (what === 'keep') void keeping.run();
  else file.value?.click();
}
function onFile() {
  const from = file.value?.files?.[0];
  if (from) void adding.run(from);
  file.value!.value = ''; // so that the same file can be chosen again
}
</script>

<template>
  <aside class="shapes" aria-label="Shapes">
    <header class="shapes__head">
      <SearchField v-model="search" label="Find a shape" @enter="groups[0] && put(groups[0].shapes[0])" />
      <AppMenu :items="actions" label="Custom shapes" button-class="icon-btn sm" @select="act" />
      <button type="button" class="icon-btn sm" title="Close shapes" aria-label="Close shapes" @click="emit('close')"><AppIcon name="close" /></button>
      <input ref="file" type="file" accept=".excalidrawlib,application/json" hidden @change="onFile">
    </header>
    <div class="shapes__groups">
      <section v-for="{ group, shapes } in groups" :key="group" :aria-label="group">
        <h2 class="eyebrow">{{ group }}</h2>
        <ul>
          <li v-for="shape in shapes" :key="shape.id">
            <button type="button" class="shapes__one" draggable="true" :title="shape.name" @click="put(shape)" @dragstart="onDrag($event, shape)">
              <ShapePicture :shape="shape" :picture="stock.picture" :dark="canvas.dark.value" />
              <span>{{ shape.name }}</span>
            </button>
            <button v-if="isOwn(group)" type="button" class="shapes__remove" :title="t('Remove “{0}”', shape.name)" :aria-label="t('Remove “{0}”', shape.name)" @click="removing.run(shape)">
              <AppIcon name="close" :size="11" />
            </button>
          </li>
        </ul>
      </section>
      <p v-if="ready.length && !groups.length" class="shapes__none">No shapes match “{{ search.trim() }}”.</p>
    </div>
  </aside>
</template>

<style scoped>
.shapes {
  display: flex;
  flex: none;
  flex-direction: column;
  width: 264px;
  min-height: 0;
  border-left: 1px solid var(--rule);
  background: var(--bg);
}
.shapes__head {
  display: flex;
  flex: none;
  align-items: center;
  gap: 4px;
  padding: 8px 8px 8px 12px;
}
.shapes__groups {
  flex: 1;
  min-height: 0;
  padding: 0 8px 12px;
  overflow-y: auto;
}
.shapes__groups h2 {
  margin: 8px 4px 4px;
}
.shapes__groups ul {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.shapes__groups li {
  position: relative;
}
.shapes__one {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  width: 100%;
  padding: 8px 4px 6px;
  border: 0;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.shapes__one > span:last-child {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.shapes__one:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.shapes__remove {
  position: absolute;
  top: 2px;
  right: 2px;
  display: flex;
  padding: 3px;
  border: 0;
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-3);
  cursor: pointer;
  opacity: 0;
}
li:hover > .shapes__remove,
.shapes__remove:focus-visible {
  opacity: 1;
}
@media (hover: none) {
  .shapes__remove {
    opacity: 1;
  }
}
.shapes__remove:hover {
  color: var(--err-ink);
}
.shapes__none {
  margin: 16px 4px;
  color: var(--ink-3);
}
@media (max-width: 720px) {
  .shapes {
    position: absolute;
    inset: 0;
    z-index: 5;
    width: auto;
    border-left: 0;
  }
}
</style>
