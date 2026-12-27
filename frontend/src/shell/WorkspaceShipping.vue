<script setup lang="ts">
// How the work of a workspace ships: one choice that all its repositories follow,
// and one of its own for each that is different.
import { computed } from 'vue';
import type { Workspace } from '../api/types';
import type { Shipping } from '../api/types.gen';
import { shortPath } from '../lib/workspaceName';
import ShippingOffers from '../shipping/ShippingOffers.vue';
import ShippingSentence from '../shipping/ShippingSentence.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows, whose repositories can be asked. */ open: boolean; /** What is being saved. */ busy: (part: string) => boolean }>();
const emit = defineEmits<{ save: [patch: { shipping: Shipping } | { shipping_of: Record<string, Shipping> } | { recorded: boolean }] }>();

const nameOf = (folder: string) => folder.split(/[\\/]/).filter(Boolean).at(-1) ?? folder;
const own = computed(() => props.workspace.folders.filter((f) => props.workspace.shipping_of?.[f]));
const others = computed(() => props.workspace.folders.filter((f) => !props.workspace.shipping_of?.[f]).map((f) => ({ id: f, label: nameOf(f), hint: shortPath(f) })));

function set(folder: string, shipping: Shipping) {
  emit('save', { shipping_of: { ...props.workspace.shipping_of, [folder]: shipping } });
}
function follow(folder: string) {
  const { [folder]: _, ...rest } = props.workspace.shipping_of ?? {};
  emit('save', { shipping_of: rest });
}
</script>

<template>
  <ShippingOffers v-if="open" />
  <div class="card choices">
    <ShippingSentence :shipping="workspace.shipping" of="the workspace" @change="emit('save', { shipping: $event })" />
    <div v-for="folder in own" :key="folder" class="choices__own">
      <h4 :title="folder">{{ nameOf(folder) }}</h4>
      <button type="button" class="icon-btn sm" :aria-label="`Ship ${nameOf(folder)} like the others`" title="Ship it like the others" @click="follow(folder)">
        <AppIcon name="close" :size="13" />
      </button>
      <ShippingSentence :shipping="workspace.shipping_of![folder]" :of="nameOf(folder)" @change="set(folder, $event)" />
    </div>
  </div>
  <AppMenu
    v-if="workspace.folders.length > 1 && others.length" label="Different for a repository" align="start" button-class="btn quiet choices__add" :items="others"
    @select="set($event, workspace.shipping)"
  ><AppIcon name="add" :size="14" /> Different for a repository</AppMenu>
  <div class="card choices__record">
    <div class="row">
      <span class="row-main">
        <span class="row-title">Commits say who accepted the work</span>
        <span class="row-help">With the task, and what had tested and reviewed it. Everybody who can read the repository sees it.</span>
      </span>
      <span class="row-end">
        <AppSwitch :on="workspace.recorded" label="Commits say who accepted the work" hide-label :busy="busy('recorded')" @change="emit('save', { recorded: $event })" />
      </span>
    </div>
  </div>
</template>

<style scoped>
.choices {
  padding: 8px 12px;
}
.choices__record {
  margin-top: 8px;
}
.choices__own {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--rule);
}
.choices__own h4 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.choices__own > :last-child {
  grid-column: 1 / -1;
}
:global(.choices__add) {
  margin-top: 6px;
}
</style>
