<script setup lang="ts">
// How finished work of a workspace is merged and released: one way that all its repositories
// follow, and one of its own for each that is different. A change is saved as it is made.
import { computed } from 'vue';
import type { Workspace } from '../api/types';
import type { Shipping } from '../api/types.gen';
import { basename } from '../lib/paths';
import { shortPath } from '../lib/workspaceName';
import ErrorSources from '../production/ErrorSources.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import ShippingOffers from './ShippingOffers.vue';
import ShipSettings from './ShipSettings.vue';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows, whose repositories can be asked. */ open: boolean }>();
const emit = defineEmits<{ save: [change: Pick<Workspace, 'shipping'> | Pick<Workspace, 'shipping_of'>] }>();

const own = computed(() => props.workspace.folders.filter((f) => props.workspace.shipping_of[f]));
const others = computed(() => props.workspace.folders.filter((f) => !props.workspace.shipping_of[f]).map((f) => ({ id: f, label: basename(f), hint: shortPath(f) })));
const set = (folder: string, shipping: Shipping) => emit('save', { shipping_of: { ...props.workspace.shipping_of, [folder]: shipping } });
function follow(folder: string) {
  const { [folder]: _, ...rest } = props.workspace.shipping_of;
  emit('save', { shipping_of: rest });
}
</script>

<template>
  <SettingsCard title="Shipping" bare>
    <ShippingOffers v-if="open" />
    <ShipSettings :shipping="workspace.shipping" of="the workspace" @change="emit('save', { shipping: $event })" />
    <ErrorSources v-if="open" />
  </SettingsCard>
  <SettingsCard v-for="folder in own" :key="folder" :title="basename(folder)">
    <template #state>
      <button type="button" class="icon-btn sm" :aria-label="`Use the workspace setup for ${basename(folder)}`" title="Use the workspace setup" @click="follow(folder)"><AppIcon name="close" :size="13" /></button>
    </template>
    <ShipSettings :shipping="workspace.shipping_of[folder]!" :of="basename(folder)" @change="set(folder, $event)" />
  </SettingsCard>
  <div v-if="workspace.folders.length > 1 && others.length">
    <AppMenu label="Override for a repository" align="start" button-class="btn quiet at-edge" :items="others" @select="set($event, workspace.shipping)"><AppIcon name="add" :size="14" /> Override</AppMenu>
  </div>
</template>
