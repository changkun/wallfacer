<script setup lang="ts">
// Who is signed in, at the foot of the rail, with a menu: the organization, Usage, Docs, the
// shortcuts and the theme, and the way out. It is there without a sign-in as well, because of these
// pages. The settings have a button of their own beside it, and are in the menu while the rail is
// folded. The sheet of a phone has the pages itself, and there it is the account alone.
import { computed, ref } from 'vue';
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
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { THEMES, usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import DeviceSignInModal from './DeviceSignInModal.vue';
import { nameOf, standing } from './account';
import { ACCOUNT_PAGES, entryAt, SETTINGS_PAGE } from './nav';
import PageSign from '../ui/PageSign.vue';
import { useSignIn } from './useSignIn';
import { t } from '../i18n';

const props = defineProps<{ collapsed: boolean; /** Without what is not about who is signed in. */ account?: boolean }>();

const auth = useAuthStore();
const config = useConfigStore();
const prefs = usePrefsStore();
const ui = useUiStore();
const workspace = useOpenWorkspaceStore();
const route = useRoute();
const { theme } = storeToRefs(prefs);
const { modalOpen, modalProps, ...signIn } = useSignIn();

const signInOffered = computed(() => config.server?.auth_enabled === true);
const me = computed(() => (signInOffered.value ? auth.me : null));

/** The release that is newer than the one that runs. */
const newer = computed(() => (props.account ? undefined : config.server?.newer?.version));

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });

const name = computed(() => (me.value ? nameOf(me.value) : signInOffered.value ? t('Not signed in') : t('Personal')));
const title = computed(() => (me.value ? name.value : t('Account and docs')));
const line = computed(() => (me.value ? standing(me.value) : name.value));
const news = computed(() => (newer.value ? t('{0} is available', newer.value) : ''));
const pages = computed(() => (props.collapsed ? [SETTINGS_PAGE, ...ACCOUNT_PAGES] : ACCOUNT_PAGES));
const page = computed(() => entryAt(pages.value, route)?.id);
const here = computed(() => !props.account && !!page.value);

const PERSONAL = { id: '', name: t('Personal') };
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
const signOut = useAction(() => auth.logout(), { failed: t('You were not signed out.') });
function leave() {
  close();
  void signOut.run();
}
</script>

<template>
  <button v-if="account && !me" type="button" class="btn quiet block" @click="start"><AppIcon name="user" :size="14" /> Sign in</button>
  <button
    v-else ref="button" type="button" class="account-button" :class="{ 'account-button--fold': collapsed, 'is-here': here }"
    :title="collapsed ? name : undefined" :aria-label="[title, line, news].filter(Boolean).join('. ')"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <PersonMark v-if="me" class="account-person" :name="nameOf(me)" :picture="me.avatar_url" :initials="me.initials" />
    <AppIcon v-else class="account-mark" name="user" :size="18" />
    <template v-if="!collapsed">
      <span class="account-title">{{ name }}</span>
      <span v-if="me?.org_name" class="account-line">{{ me.org_name }}</span>
    </template>
    <PageSign v-if="newer" class="account-news" :sign="{ text: news }" />
    <AppIcon v-if="!collapsed" name="chevron-up" :size="14" />
  </button>

  <Teleport to="body">
    <div v-if="open" ref="panel" class="account-panel pop" role="dialog" :aria-label="title" :style="style">
      <div v-if="me" class="account-head">
        <span class="account-title">{{ nameOf(me) }}</span>
        <span v-if="me.email !== nameOf(me)" class="account-line">{{ me.email }}</span>
      </div>
      <div v-if="organizations.length" class="menu-rows" role="group" aria-label="Organization">
        <div class="eyebrow menu-rows__name">Organization</div>
        <button
          v-for="o in organizations" :key="o.id" type="button" class="list-row account-row" :aria-pressed="o.id === (me?.org_id ?? '')"
          :disabled="switching !== null" @click="switchTo(o.id)"
        >
          <AppIcon :name="o.id ? 'folder' : 'user'" />
          <span class="list-row__name">{{ o.name || o.id }}</span>
          <span v-if="switching === o.id" class="list-row__beside list-row__end">Opening…</span>
          <span v-else-if="'owner' in o && o.owner" class="list-row__beside list-row__end">Owner</span>
          <AppIcon v-if="o.id === (me?.org_id ?? '')" class="list-row__end account-check" name="check" />
        </button>
      </div>
      <div v-if="!account" class="menu-rows">
        <RouterLink
          v-for="p in pages" :key="p.id" :to="p.to" class="list-row account-row" :data-nav="p.id"
          :aria-current="page === p.id ? 'page' : undefined" @click="close"
        >
          <AppIcon :name="p.icon" />
          <span class="list-row__name">{{ p.label }}</span>
          <SpentLately v-if="p.id === 'analytics' && workspace.id" class="list-row__beside list-row__end" />
        </RouterLink>
        <button type="button" class="list-row account-row" @click="showShortcuts">
          <AppIcon name="keyboard" />
          <span class="list-row__name">Shortcuts</span>
          <kbd class="list-row__beside list-row__end">{{ hint('help') }}</kbd>
        </button>
        <!-- A link marks itself as the open page unless it is told not to. The button of the settings has the mark. -->
        <RouterLink v-if="newer" to="/settings?tab=about" class="list-row account-row" :aria-current="undefined" @click="close">
          <AppIcon name="download" />
          <span class="list-row__name">Update</span>
          <span class="list-row__beside list-row__end">{{ newer }}</span>
        </RouterLink>
        <div class="list-row account-theme">
          <AppIcon name="contrast" />
          <span class="list-row__name">Theme</span>
          <AppSegments class="list-row__end" label="Theme" :options="THEMES" compact :model-value="theme" @update:model-value="prefs.setTheme" />
        </div>
      </div>
      <div v-if="signInOffered" class="menu-rows">
        <button v-if="me" type="button" class="list-row account-row" @click="leave"><AppIcon name="sign-out" /><span class="list-row__name">Sign out</span></button>
        <button v-else type="button" class="list-row account-row" @click="start"><AppIcon name="user" /><span class="list-row__name">Sign in</span></button>
      </div>
    </div>
  </Teleport>

  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.retry()" />
</template>

<style scoped>
.account-button {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  width: 100%;
  min-width: 0;
  min-height: var(--h-control);
  padding: 0 var(--row-reach);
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
}
/* Beside the icon and not on it, also when that is the portrait of the person. */
.account-button--fold > .account-news {
  top: 2px;
  left: 29px;
}
.account-button > .account-mark {
  margin-left: 0;
}
.account-button:hover > .account-mark,
.account-button:is(.is-here, [aria-expanded='true']) > .account-mark {
  color: var(--ink);
}
.account-person {
  /* It is 2px wider than the icons of the pages, the name stands under theirs. */
  margin: 0 -1px;
}
.account-title,
.account-line {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.account-head > span {
  display: block;
}
.account-head > .account-title {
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
  padding: 10px 15px;
  border-bottom: 1px solid var(--rule);
}
.list-row > .account-check {
  color: var(--ink);
}
/* What one presses is in it, and ends where the words of the others do. */
.account-theme .seg {
  margin-right: -4px;
}
</style>
