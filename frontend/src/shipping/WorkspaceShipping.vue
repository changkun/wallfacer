<script setup lang="ts">
// How finished work of a workspace gets to a release: one way that all its repositories
// follow, and one of its own for each that is different. A change is saved as it is made; a
// suggestion that the person changes first is saved when they say so.
import { computed } from 'vue';
import type { Workspace } from '../api/types';
import type { Shipping } from '../api/types.gen';
import { shortPath } from '../lib/workspaceName';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { changeOf, type Offer, type Patch } from './choices';
import OfferCards from './OfferCards.vue';
import ShipFlow from './ShipFlow.vue';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows, whose repositories can be asked. */ open: boolean; /** The suggestion that is on the page already. */ above?: Offer }>();
const emit = defineEmits<{ save: [change: ReturnType<typeof changeOf>] }>();
/** A suggestion that is not saved yet. */
const draft = defineModel<Patch | null>('draft', { default: null });

const nameOf = (folder: string) => folder.split(/[\\/]/).filter(Boolean).at(-1) ?? folder;
const written = computed(() => ({ shipping: props.workspace.shipping, shipping_of: props.workspace.shipping_of, ...draft.value }));
const own = computed(() => props.workspace.folders.filter((f) => written.value.shipping_of[f]));
const others = computed(() => props.workspace.folders.filter((f) => !written.value.shipping_of[f]).map((f) => ({ id: f, label: nameOf(f), hint: shortPath(f) })));

function change(patch: Patch) {
  if (draft.value) draft.value = { ...draft.value, ...patch };
  else emit('save', changeOf(patch, props.workspace));
}
const set = (folder: string, shipping: Shipping) => change({ shipping_of: { ...written.value.shipping_of, [folder]: shipping } });
function follow(folder: string) {
  const { [folder]: _, ...rest } = written.value.shipping_of;
  change({ shipping_of: rest });
}
function save() {
  if (draft.value) emit('save', changeOf(draft.value, props.workspace));
  draft.value = null;
}
</script>

<template>
  <OfferCards v-if="open && !draft" :above="above" />
  <ShipFlow :shipping="written.shipping" :check="draft?.check" of="the workspace" @change="change({ shipping: $event })" @check="draft = { ...draft!, check: $event }" />
  <section v-for="folder in own" :key="folder" class="own-way" :aria-label="nameOf(folder)">
    <h4 :title="folder">{{ nameOf(folder) }}</h4>
    <button type="button" class="icon-btn sm" :aria-label="`Use the workspace setup for ${nameOf(folder)}`" title="Use the workspace setup" @click="follow(folder)">
      <AppIcon name="close" :size="13" />
    </button>
    <ShipFlow :shipping="written.shipping_of[folder]!" :of="nameOf(folder)" @change="set(folder, $event)" />
  </section>
  <AppMenu
    v-if="workspace.folders.length > 1 && others.length" label="Override for a repository" align="start" button-class="btn quiet at-edge own-way__add" :items="others"
    @select="set($event, written.shipping)"
  ><AppIcon name="add" :size="14" /> Override for a repository</AppMenu>
  <div v-if="draft" class="own-way__draft">
    <button type="button" class="btn" @click="save">Save</button>
    <button type="button" class="btn quiet" @click="draft = null">Cancel</button>
  </div>
</template>

<style scoped>
.own-way {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  gap: 8px;
  margin-top: 20px;
}
.own-way h4 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.own-way > :last-child {
  grid-column: 1 / -1;
}
.own-way__draft {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 16px;
}
:global(.own-way__add) {
  margin-top: 10px;
}
</style>
