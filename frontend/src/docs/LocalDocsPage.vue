<script setup lang="ts">
// The docs that come with the program: the list of pages, the page, and its
// contents beside the text, or in a menu where the text would get too narrow.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import type { DocEntry } from '../api/types';
import { ApiError, request } from '../api/client';
import { t } from '../i18n';
import { call } from '../stores/call';
import { enhanceMermaid, watchThemeReinit } from '../ui/diagram/diagrams';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { useWideTables } from '../ui/goesOn';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageList from '../ui/PageList.vue';
import { useResource } from '../ui/resource';
import { useSize } from '../lib/useSize';
import { docPage, headingRead, inThisLanguage, type DocPage } from './page';

const FIRST = 'guide/getting-started';
const CATEGORY: Record<string, string> = { guide: t('Guide'), internals: t('Technical reference') };

const route = useRoute();
const router = useRouter();
/** The page that the address names, or ''. While the docs are being left, it is already another one. */
const named = computed<string>((before) => (route.path.startsWith('/docs') ? /^\/docs\/(.+?)\/?$/.exec(route.path)?.[1] ?? '' : before ?? ''));
const slug = computed(() => named.value || FIRST);
const address = (entry: { slug: string }) => `/docs/${entry.slug}`;

const list = useResource((signal) => call('GET /api/docs', { query: inThisLanguage(), signal }));
const sectionOf = (entry: DocEntry) => entry.section || CATEGORY[entry.category] || entry.category;
const sections = computed(() => {
  const all = list.data.value ?? [];
  return [...new Set(all.map(sectionOf))].map((name) => ({
    name, entries: all.filter((e) => sectionOf(e) === name).map((e) => ({ id: e.slug, label: e.title, to: address(e) })),
  }));
});

/** null is a page that the docs do not have. */
const page = useResource<DocPage | null>(async (signal) => {
  const asked = slug.value;
  try {
    const read = async (query = '') => (await request('GET', `/api/docs/${encodeURI(asked)}${query}`, { signal })).text();
    const { lang } = inThisLanguage();
    const [english, text] = await Promise.all([read(), lang ? read(`?lang=${lang}`) : undefined]);
    return text === undefined || text === english ? docPage(english, asked) : docPage(text, asked, { language: lang!, english });
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}, { forgetOn: [slug] });

const title = computed(() => {
  if (page.data.value === null) return t('Page not found');
  return page.data.value?.title || list.data.value?.find((e) => e.slug === slug.value)?.title || '\u00a0';
});

// The pages before and after this one, in the order of the list.
const neighbors = computed(() => {
  const all = list.data.value ?? [];
  const at = all.findIndex((e) => e.slug === slug.value);
  return { before: all[at - 1], after: at < 0 ? undefined : all[at + 1] };
});

const frame = ref<{ reader: HTMLElement | null } | null>(null);
const reader = computed(() => frame.value?.reader ?? null);
/** Beside the contents, the text would have fewer than some 60 letters in a line. */
const size = useSize(reader);
const narrow = computed(() => size.width > 0 && size.width <= 700);
const body = ref<HTMLElement | null>(null);
const contents = computed(() => (page.data.value && page.data.value.contents.length > 1 ? page.data.value.contents : []));
const read = ref('');

// The section that was asked for. It keeps its place while pictures and
// diagrams above it take theirs, until the reader scrolls.
let asked = '';
const place = (id: string) => body.value?.querySelector<HTMLElement>(`#${CSS.escape(id)}`);
function keepPlace() {
  if (asked) place(asked)?.scrollIntoView({ block: 'start' });
}
function mark() {
  const el = reader.value;
  if (!el || !contents.value.length) return;
  // The bar lies over the first lines of what the reader shows.
  const bar = parseFloat(getComputedStyle(el).paddingTop) || 0;
  const zero = el.getBoundingClientRect().top + bar - el.scrollTop;
  const tops = contents.value.map((h) => (place(h.id)?.getBoundingClientRect().top ?? 0) - zero);
  read.value = asked && contents.value.some((h) => h.id === asked)
    ? asked
    : contents.value[headingRead(tops, el.scrollTop, el.clientHeight - bar, el.scrollHeight - bar)].id;
}
function release() { asked = ''; }

function arrive() {
  asked = decodeURIComponent(route.hash.slice(1));
  if (asked && place(asked)) keepPlace();
  else {
    asked = '';
    reader.value?.scrollTo?.({ top: 0 });
  }
  mark();
}

useWideTables(body, () => page.data.value);
watch([page.data, body], async ([now, el]) => {
  if (!now || !el) return;
  await nextTick();
  arrive();
  await enhanceMermaid(el);
  keepPlace();
  mark();
}, { flush: 'post' });
watch(() => [route.path, route.hash], ([path], [before]) => { if (path === before && page.data.value) arrive(); });

function goTo(id: string) {
  if (route.hash === `#${id}`) arrive();
  else void router.push({ hash: `#${id}` });
}

/** A link in the text to another page or section opens here, unless a new tab is asked for. */
function onLink(e: MouseEvent) {
  const href = (e.target as Element).closest('a')?.getAttribute('href');
  if (!href || !/^(\/docs\/|#)/.test(href) || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  if (href.startsWith('#')) goTo(decodeURIComponent(href.slice(1)));
  else void router.push(href);
}

onMounted(watchThemeReinit);
</script>

<template>
  <PageList
    ref="frame" label="Docs" home="/docs" :groups="sections" :open="slug" :chosen="!!named"
    @scroll.passive="mark" @wheel.passive="release" @touchmove.passive="release" @keydown="release" @pointerdown="release"
  >
    <template v-if="!list.data.value" #instead>
      <LoadState :of="list" failed="The list of pages could not be loaded." />
    </template>
    <template #default="{ listed }"><PageFrame :title="listed ? '' : title">
      <template v-if="contents.length && narrow && !listed" #actions>
        <AppMenu label="Contents" button-class="btn quiet at-edge" :items="contents.map((h) => ({ id: h.id, label: h.text }))" @select="goTo">
          Contents <AppIcon name="chevron-down" :size="12" />
        </AppMenu>
      </template>
      <LoadState :of="page" failed="The page could not be loaded." :is-empty="(p) => p === null">
        <template #empty>
          <p class="docs__none"><RouterLink class="link" :to="`/docs/${FIRST}`">Open guide</RouterLink></p>
        </template>
        <template #default="{ value }">
          <div :class="{ docs__columns: !narrow }">
            <article>
              <!-- eslint-disable-next-line vue/no-v-html -- made by renderDocument -->
              <div ref="body" class="docs__text prose-content" @click="onLink" @load.capture="keepPlace" v-html="value!.html" />
              <nav v-if="neighbors.before || neighbors.after" class="docs__next" aria-label="Next pages">
                <RouterLink v-if="neighbors.before" class="link" :to="address(neighbors.before)"><AppIcon name="chevron-left" :size="14" />{{ neighbors.before.title }}</RouterLink>
                <RouterLink v-if="neighbors.after" class="link docs__after" :to="address(neighbors.after)">{{ neighbors.after.title }}<AppIcon name="chevron-right" :size="14" /></RouterLink>
              </nav>
            </article>
            <nav v-if="contents.length && !narrow" class="docs__contents" aria-label="Contents">
              <div class="eyebrow">Contents</div>
              <a
                v-for="h in contents" :key="h.id" :href="`#${h.id}`" :class="{ on: h.id === read, deep: h.level === 3 }"
                :aria-current="h.id === read ? 'location' : undefined" @click.exact.prevent="goTo(h.id)"
              >{{ h.text }}</a>
            </nav>
          </div>
        </template>
      </LoadState>
    </PageFrame></template>
  </PageList>
</template>

<style scoped>
.docs__columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 176px;
  gap: 28px;
}
.docs__columns > article {
  min-width: 0;
}
.docs__columns > article:only-child {
  grid-column: 1 / -1;
}
.docs__text :deep(:is(h2, h3)) {
  scroll-margin-top: 16px;
}
.docs__text :deep(a) {
  color: var(--accent-ink);
}
.docs__next {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  margin-top: 32px;
  padding-top: 16px;
  border-top: 1px solid var(--rule);
  font-size: var(--fs-base);
}
.docs__next > a {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.docs__after {
  margin-left: auto;
}
.docs__contents {
  position: sticky;
  top: 24px;
  align-self: start;
  max-height: calc(100dvh - 64px - var(--under-bar));
  overflow-y: auto;
}
.docs__contents > .eyebrow {
  margin-bottom: 6px;
}
.docs__contents > a {
  display: block;
  padding: 3px 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-3);
  text-decoration: none;
}
.docs__contents > a.deep {
  padding-left: 12px;
}
.docs__contents > a:hover {
  color: var(--ink);
}
.docs__contents > a.on {
  color: var(--accent-ink);
}
.docs__none {
  margin: 0;
  color: var(--ink-2);
}
</style>
