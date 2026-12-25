<script setup lang="ts">
// The menu at the foot of the rail: Settings, Docs and the theme, and the
// account where the server has a sign-in. It is there without one as well,
// because it is the way to the settings.
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { storeToRefs } from 'pinia';
import AppIcon from '../ui/AppIcon.vue';
import { useAction } from '../ui/action';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { hint } from '../ui/shortcuts';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { usePrefsStore } from '../stores/prefs';
import DeviceSignInModal from './DeviceSignInModal.vue';
import { nameOf, standing } from './account';
import { MENU_PAGES, pageOf } from './nav';
import { useSignIn } from './useSignIn';

defineProps<{ collapsed: boolean }>();

const auth = useAuthStore();
const config = useConfigStore();
const prefs = usePrefsStore();
const route = useRoute();
const { theme } = storeToRefs(prefs);
const { modalOpen, modalProps, ...signIn } = useSignIn();

const signInOffered = computed(() => config.server?.auth_enabled === true);
watch(signInOffered, (on) => { if (on && !auth.loaded) void auth.fetchMe(); }, { immediate: true });
const me = computed(() => (signInOffered.value ? auth.me : null));

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });

const title = computed(() => (me.value ? nameOf(me.value) : 'Settings and docs'));
const line = computed(() => (me.value ? standing(me.value) : signInOffered.value ? 'Not signed in' : ''));
const page = computed(() => pageOf(route.path)?.id);
const here = computed(() => MENU_PAGES.some((p) => p.id === page.value));

const THEMES = [['light', 'Light'], ['dark', 'Dark'], ['auto', 'System']] as const;

const PERSONAL = { id: '', name: 'Personal' };
const organizations = computed(() => (me.value?.orgs?.length ? [PERSONAL, ...me.value.orgs] : []));
const change = useAction((id: string) => auth.switchOrg(id), { failed: 'The organization was not changed.' });
/** The id of the organization that is being opened. */
const switching = ref<string | null>(null);
async function switchTo(id: string) {
  if (id === (me.value?.org_id ?? '')) return;
  // The switch goes through the same redirect as a sign-in.
  if (!signIn.redirectEnabled.value) return signIn.failRedirectUnavailable();
  switching.value = id;
  // Once it went through, the browser is on its way to another page.
  if (!await change.run(id)) switching.value = null;
}

function start() {
  close();
  signIn.start();
}
function leave() {
  close();
  void auth.logout();
}
</script>

<template>
  <button
    ref="button" type="button" class="account-button" :class="{ 'account-button--fold': collapsed, 'is-here': here }"
    :title="collapsed ? title : undefined" :aria-label="[title, line].filter(Boolean).join('. ')"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <span class="account-mark" :class="{ 'account-mark--person': me }" aria-hidden="true">
      <img v-if="me?.avatar_url" :src="me.avatar_url" alt="" referrerpolicy="no-referrer">
      <template v-else-if="me">{{ me.initials || nameOf(me).slice(0, 1).toUpperCase() }}</template>
      <AppIcon v-else name="settings" />
    </span>
    <template v-if="!collapsed">
      <span class="account-title">{{ title }}</span>
      <span v-if="me" class="account-line">{{ line }}</span>
      <AppIcon name="chevron-up" :size="12" />
    </template>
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
        </RouterLink>
        <div class="account-row account-theme">
          <AppIcon name="contrast" :size="14" />
          <span class="account-title">Theme</span>
          <span class="seg compact" role="group" aria-label="Theme">
            <button
              v-for="[value, label] in THEMES" :key="value" type="button" class="seg-btn" :class="{ on: theme === value }"
              :aria-pressed="theme === value" @click="prefs.setTheme(value)"
            >{{ label }}</button>
          </span>
        </div>
      </div>
      <div v-if="signInOffered" class="account-part">
        <button v-if="me" type="button" class="account-row" @click="leave"><AppIcon name="sign-out" :size="14" />Sign out</button>
        <button v-else type="button" class="account-row" @click="start"><AppIcon name="user" :size="14" />Sign in via latere.ai</button>
      </div>
    </div>
  </Teleport>

  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.start()" />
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
.account-button--fold {
  justify-content: center;
  padding: 0;
}
.account-mark {
  display: grid;
  place-items: center;
  flex: none;
  color: var(--ink-3);
}
.account-button:is(:hover, .is-here, [aria-expanded='true']) > .account-mark {
  color: var(--ink);
}
.account-mark.account-mark--person {
  width: 20px;
  height: 20px;
  /* The name beside it stands under the names of the pages. */
  margin: 0 -2px;
  overflow: hidden;
  border-radius: 50%;
  font-size: var(--fs-9);
  font-weight: var(--fw-medium);
  background: var(--ink);
  color: var(--bg);
}
.account-mark > img {
  width: 100%;
  height: 100%;
  object-fit: cover;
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
  color: var(--accent-ink);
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
