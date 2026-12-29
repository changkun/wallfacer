<script setup lang="ts">
// The menu at the foot of the rail: Settings, Analytics, Docs, the shortcuts and the theme, and the
// account where the server has a sign-in. It is there without one as well,
// because it is the way to the settings.
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { storeToRefs } from 'pinia';
import SpentLately from '../analytics/SpentLately.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppSegments from '../ui/AppSegments.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useAction } from '../ui/action';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { hint } from '../ui/shortcuts';
import { useWhileSeen } from '../ui/whileSeen';
import { PHONE, useMedia } from '../lib/useSize';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { THEMES, usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import DeviceSignInModal from './DeviceSignInModal.vue';
import { nameOf, standing } from './account';
import { MENU_PAGES, pageOf } from './nav';
import PageSign from './PageSign.vue';
import { useSignIn } from './useSignIn';

defineProps<{ collapsed: boolean }>();
const HOUR_MS = 3_600_000;

const auth = useAuthStore();
const config = useConfigStore();
const prefs = usePrefsStore();
const ui = useUiStore();
const phone = useMedia(PHONE);
const workspace = useOpenWorkspaceStore();
const route = useRoute();
const { theme } = storeToRefs(prefs);
const { modalOpen, modalProps, ...signIn } = useSignIn();

const signInOffered = computed(() => config.server?.auth_enabled === true);
watch(signInOffered, (on) => { if (on && !auth.loaded) void auth.fetchMe(); }, { immediate: true });
const me = computed(() => (signInOffered.value ? auth.me : null));

/** The release that is newer than the one that runs. The server can find it while the page is open. */
const newer = computed(() => config.server?.newer?.version);
useWhileSeen(config.load, HOUR_MS);

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });

const title = computed(() => (me.value ? nameOf(me.value) : 'Settings and docs'));
const line = computed(() => (me.value ? standing(me.value) : signInOffered.value ? 'Not signed in' : ''));
const news = computed(() => (newer.value ? `${newer.value} is available` : ''));
const page = computed(() => pageOf(route)?.id);
const here = computed(() => MENU_PAGES.some((p) => p.id === page.value));

const PERSONAL = { id: '', name: 'Personal' };
const organizations = computed(() => (me.value?.orgs?.length ? [PERSONAL, ...me.value.orgs] : []));
/** The id of the organization that is being opened. */
const switching = ref<string | null>(null);
async function switchTo(id: string) {
  if (id === (me.value?.org_id ?? '')) return;
  switching.value = id;
  const under = await signIn.changeTo(id);
  // Without a dialog the browser is on its way to another page.
  if (under && !modalOpen.value) return;
  switching.value = null;
  if (under) close();
}

function showShortcuts() {
  close();
  ui.showShortcuts = true;
}
function start() {
  close();
  signIn.start();
}
const signOut = useAction(() => auth.logout(), { failed: 'You were not signed out.' });
function leave() {
  close();
  void signOut.run();
}
</script>

<template>
  <button
    ref="button" type="button" class="account-button" :class="{ 'account-button--fold': collapsed, 'is-here': here }"
    :title="collapsed ? title : undefined" :aria-label="[title, line, news].filter(Boolean).join('. ')"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <PersonMark v-if="me" class="account-person" :name="nameOf(me)" :picture="me.avatar_url" :initials="me.initials" />
    <AppIcon v-else class="account-mark" name="settings" />
    <template v-if="!collapsed">
      <span class="account-title">{{ me ? title : 'Settings' }}</span>
      <span v-if="me" class="account-line">{{ line }}</span>
    </template>
    <PageSign v-if="newer" class="account-news" :sign="{ text: news }" />
    <AppIcon v-if="!collapsed" name="chevron-up" :size="12" />
  </button>

  <Teleport to="body">
    <div v-if="open" ref="panel" class="account-panel pop" role="dialog" :aria-label="title" :style="style">
      <div v-if="me" class="account-head">
        <span class="account-title">{{ nameOf(me) }}</span>
        <span v-if="me.email !== nameOf(me)" class="account-line">{{ me.email }}</span>
      </div>
      <div v-if="organizations.length" class="account-part" role="group" aria-label="Organization">
        <div class="eyebrow account-group">Organization</div>
        <button
          v-for="o in organizations" :key="o.id" type="button" class="account-row" :aria-pressed="o.id === (me?.org_id ?? '')"
          :disabled="switching !== null" @click="switchTo(o.id)"
        >
          <AppIcon :name="o.id ? 'folder' : 'user'" :size="14" />
          <span class="account-title">{{ o.name || o.id }}</span>
          <span v-if="switching === o.id" class="account-line">Opening…</span>
          <span v-else-if="'owner' in o && o.owner" class="account-line">Owner</span>
          <AppIcon v-if="o.id === (me?.org_id ?? '')" class="account-check" name="check" :size="14" />
        </button>
      </div>
      <div class="account-part">
        <RouterLink
          v-for="p in MENU_PAGES" :key="p.id" :to="p.to" class="account-row" :data-nav="p.id"
          :aria-current="page === p.id ? 'page' : undefined" @click="close"
        >
          <AppIcon :name="p.icon" :size="14" />
          <span class="account-title">{{ p.label }}</span>
          <kbd v-if="p.id === 'settings'" class="account-line">{{ hint('settings') }}</kbd>
          <SpentLately v-else-if="p.id === 'analytics' && workspace.id" class="account-line" />
        </RouterLink>
        <button v-if="!phone" type="button" class="account-row" @click="showShortcuts">
          <AppIcon name="keyboard" :size="14" />
          <span class="account-title">Shortcuts</span>
          <kbd class="account-line">{{ hint('help') }}</kbd>
        </button>
        <!-- A link marks itself as the open page unless it is told not to. That is Settings here. -->
        <RouterLink v-if="newer" to="/settings?tab=about" class="account-row" :aria-current="undefined" @click="close">
          <AppIcon name="download" :size="14" />
          <span class="account-title">Update</span>
          <span class="account-line">{{ newer }}</span>
        </RouterLink>
        <div class="account-row account-theme">
          <AppIcon name="contrast" :size="14" />
          <span class="account-title">Theme</span>
          <AppSegments label="Theme" :options="THEMES" compact :model-value="theme" @update:model-value="prefs.setTheme" />
        </div>
      </div>
      <div v-if="signInOffered" class="account-part">
        <button v-if="me" type="button" class="account-row" @click="leave"><AppIcon name="sign-out" :size="14" />Sign out</button>
        <button v-else type="button" class="account-row" @click="start"><AppIcon name="user" :size="14" />Sign in</button>
      </div>
    </div>
  </Teleport>

  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.retry()" />
</template>

<style scoped>
.account-button {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: background var(--dur-hover);
}
.account-button:hover,
.account-button[aria-expanded='true'] {
  background: var(--bg-hover);
  color: var(--ink);
}
.account-button.is-here {
  background: var(--bg-active);
  color: var(--ink);
}
.account-button > svg {
  flex: none;
  margin-left: auto;
  color: var(--ink-3);
}
.account-button > .account-news + svg {
  margin-left: 0;
}
.account-button--fold {
  position: relative;
  justify-content: center;
  padding: 0;
}
/* Beside the icon and not on it, also when that is the portrait of the person. */
.account-button--fold > .account-news {
  top: 2px;
  right: 2px;
  left: auto;
}
.account-button > .account-mark {
  margin-left: 0;
}
.account-button:hover > .account-mark,
.account-button:is(.is-here, [aria-expanded='true']) > .account-mark {
  color: var(--ink);
}
.account-person {
  /* The name beside it stands under the names of the pages. */
  margin: 0 -2px;
}
.account-title,
.account-line {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.account-head > span {
  display: block;
  line-height: 1.35;
}
.account-title {
  font-weight: var(--fw-medium);
}
.account-line {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}

.account-panel {
  z-index: var(--z-layer);
  width: 268px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.account-head {
  padding: 10px 14px;
}
.account-part {
  padding: 6px;
}
.account-head + .account-part,
.account-part + .account-part {
  border-top: 1px solid var(--rule);
}
.account-group {
  padding: 4px 8px;
}
.account-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 34px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: var(--fw-medium) var(--fs-base) / 1.35 var(--font-sans);
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}
.account-row:not(.account-theme, :disabled):hover {
  background: var(--bg-hover);
}
.account-row:disabled {
  color: var(--ink-3);
  cursor: default;
}
.account-row[aria-current] {
  background: var(--bg-active);
}
.account-row > svg {
  flex: none;
  color: var(--ink-3);
}
.account-row > .account-title {
  flex: 1;
  min-width: 0;
}
.account-row > .account-check {
  color: var(--ink);
}
.account-theme {
  padding-right: 0;
  cursor: default;
}
.account-theme .seg {
  flex: none;
}
@media (max-width: 860px) {
  .account-button {
    min-height: 40px;
  }
  kbd {
    display: none;
  }
}
</style>
