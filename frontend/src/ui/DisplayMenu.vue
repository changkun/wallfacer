<script setup lang="ts" generic="G extends string, O extends string, P extends string">
// The button with which a person decides how a page shows what it has, see lib/display. The
// page says what there is to choose from; what it does not name is not offered.
import { computed, ref } from 'vue';
import { toggled, type Finished, type Layout, type View } from '../lib/display';
import AppIcon from './AppIcon.vue';
import AppSelect from './AppSelect.vue';
import AppSwitch from './AppSwitch.vue';
import { useLayer } from './layers';
import { usePlace } from './place';

interface Choice<V extends string> { value: V; label: string; hint?: string }
const props = defineProps<{
  view: View<G, O, P>;
  /** Whether it is not the standard of the page. */
  changed: boolean;
  groups: Choice<G>[];
  orders: Choice<O>[];
  properties: Choice<P>[];
  /** What the finished ones are called, on a page that can leave them out. */
  finished?: string;
}>();
const emit = defineEmits<{ change: [Partial<View<G, O, P>>]; reset: [] }>();

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const style = usePlace(button, panel, () => open.value, { align: 'end' });
useLayer(panel, () => open.value, { modal: false, anchor: button, close: () => { open.value = false; } });

const LAYOUTS = [{ value: 'list', label: 'List', icon: 'list' }, { value: 'board', label: 'Board', icon: 'board' }] as const satisfies { value: Layout; label: string; icon: string }[];
const FINISHED: Choice<Finished>[] = [{ value: 'all', label: 'All' }, { value: 'week', label: 'Past week' }, { value: 'none', label: 'None' }];
const onBoard = computed(() => props.view.layout === 'board');
const none = computed(() => props.groups.at(-1)!.value);
const set = <K extends keyof View<G, O, P>>(key: K, value: View<G, O, P>[K]) => {
  const to = { [key]: value } as Partial<View<G, O, P>>;
  // The same twice would divide nothing.
  if (key === 'group' && value === props.view.rows) to.rows = none.value;
  emit('change', to);
};
</script>

<template>
  <button ref="button" type="button" class="icon-btn display" :class="{ on: open }" aria-label="Display" title="Display" aria-haspopup="dialog" :aria-expanded="open" @click="open = !open">
    <AppIcon name="sliders" />
    <span v-if="changed" class="display__changed" title="Not the usual view" />
  </button>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="display-menu" role="dialog" aria-label="Display" tabindex="-1" :style="style">
      <div class="display-menu__layouts" role="group" aria-label="Layout">
        <button v-for="l in LAYOUTS" :key="l.value" type="button" class="display-menu__layout" :aria-pressed="view.layout === l.value" @click="set('layout', l.value)"><AppIcon :name="l.icon" :size="18" />{{ l.label }}</button>
      </div>
      <div class="display-menu__part">
        <div v-if="groups.length > 1" class="display-menu__row">
          <span>{{ onBoard ? 'Columns' : 'Groups' }}</span>
          <AppSelect :model-value="view.group" :options="groups" :aria-label="onBoard ? 'Columns' : 'Groups'" small @update:model-value="set('group', $event)" />
        </div>
        <div v-if="onBoard && groups.length > 2" class="display-menu__row">
          <span>Rows</span>
          <AppSelect :model-value="view.rows" :options="groups.filter((g) => g.value !== view.group || g.value === none)" aria-label="Rows" small @update:model-value="set('rows', $event)" />
        </div>
        <div class="display-menu__row"><span>Order</span><AppSelect :model-value="view.order" :options="orders" aria-label="Order" small @update:model-value="set('order', $event)" /></div>
      </div>
      <div class="display-menu__part">
        <div v-if="finished" class="display-menu__row"><span>{{ finished }}</span><AppSelect :model-value="view.finished" :options="FINISHED" :aria-label="finished" small @update:model-value="set('finished', $event)" /></div>
        <AppSwitch class="display-menu__row" :on="view.empty" :label="onBoard ? 'Empty columns' : 'Empty groups'" @change="set('empty', $event)" />
      </div>
      <div class="display-menu__part">
        <span class="display-menu__label">Show</span>
        <div class="display-menu__chips" role="group" aria-label="Show">
          <button v-for="p in properties" :key="p.value" type="button" class="display-menu__chip" :aria-pressed="view.shown.includes(p.value)" @click="set('shown', toggled(view.shown, p.value, properties.map((q) => q.value)))">{{ p.label }}</button>
        </div>
      </div>
      <div class="display-menu__foot"><button type="button" class="btn quiet" :disabled="!changed" @click="emit('reset')">Reset</button></div>
    </div>
  </Teleport>
</template>

<style scoped>
.display {
  position: relative;
}
.display__changed {
  position: absolute;
  top: 5px;
  right: 5px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ink);
  box-shadow: 0 0 0 2px var(--bg);
}
.display-menu {
  z-index: var(--z-layer);
  box-sizing: border-box;
  width: 300px;
  max-width: calc(100vw - 16px);
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border: 1px solid var(--rule);
  border-radius: var(--r-xl);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
  font-size: var(--fs-base);
  outline: none;
}
.display-menu__layouts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  padding: 12px 12px 4px;
}
.display-menu__layout {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 58px;
  border: 1px solid transparent;
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.display-menu__layout:hover {
  color: var(--ink);
}
.display-menu__layout[aria-pressed="true"] {
  border-color: var(--rule-2);
  background: var(--bg-card);
  box-shadow: var(--sh-card);
  color: var(--ink);
}
.display-menu__part {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 12px;
}
.display-menu__part + .display-menu__part {
  border-top: 1px solid var(--rule);
}
.display-menu__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 30px;
  color: var(--ink-2);
}
.display-menu__label {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.display-menu__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 2px 0 4px;
}
.display-menu__chip {
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.display-menu__chip:hover {
  border-color: var(--rule-2);
  color: var(--ink);
}
.display-menu__chip[aria-pressed="true"] {
  border-color: transparent;
  background: var(--bg-active);
  color: var(--ink);
}
.display-menu__foot {
  display: flex;
  justify-content: flex-end;
  padding: 6px 8px;
  border-top: 1px solid var(--rule);
}
</style>
