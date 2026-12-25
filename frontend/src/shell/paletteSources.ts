// The chats, specs, artifacts and docs in the search. The chats and
// the artifacts are loaded when it opens, the specs when they are not there yet.
import { computed, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import { isPage, loadArtifacts } from '../artifacts/artifactList';
import type { ArtifactInfo, ChatSession } from '../api/types';
import type { DocSearchHit } from '../api/types.gen';
import { newestFirst } from '../chat/chatList';
import { useChatStore } from '../chat/chats';
import { docIndex } from '../docs/docIndex';
import { ago, instant } from '../lib/format';
import { nameOf } from '../plan/specStatus';
import { useSpecLink } from '../plan/useSpecLink';
import { useSpecStore, type Spec } from '../stores/specs';
import { useResource } from '../ui/resource';
import { find, type PaletteRow, type PaletteSource } from './palette';

export function useChatSource(now: number) {
  const router = useRouter();
  const store = useChatStore();
  // The list is kept up to date only while a chat is on the screen.
  if (!store.list.loading.value) void store.list.reload();

  const chats = computed(() => newestFirst(store.chats));
  function open(id: string) {
    store.choose(id);
    return router.push('/chat');
  }
  const row = (chat: ChatSession): PaletteRow => {
    const answering = store.isAnswering(chat.id);
    return {
      id: `chat-${chat.id}`, title: store.nameOf(chat.id), icon: 'chat', state: answering ? 'running' : undefined,
      context: answering ? 'Answering' : ago(chat.updated, now), run: () => open(chat.id),
    };
  };
  const source: PaletteSource = {
    id: 'chats', label: 'Chats', none: 'No chats yet.',
    rows: (query, limit) => find(chats.value, query, limit, (c) => ({ name: store.nameOf(c.id) })).map(row),
    total: () => chats.value.length,
    loading: () => store.list.loading.value && !store.list.data.value,
    error: () => (store.list.data.value ? '' : store.list.error.value),
  };
  return { source, chats, row, open };
}

export function useSpecSource(): PaletteSource {
  const router = useRouter();
  const store = useSpecStore();
  const link = useSpecLink();
  if (!store.tree.length) void store.fetchTree();

  const specs = computed(() => [...store.tree].sort((a, b) => (instant(b.spec.updated) || 0) - (instant(a.spec.updated) || 0)));
  const row = (spec: Spec): PaletteRow => ({
    id: `spec-${spec.workspace}-${spec.path}`, title: nameOf(spec), icon: 'plan',
    context: spec.spec.status === 'archived' ? `Archived · ${spec.path}` : spec.path,
    run: () => router.push(link(spec.path, spec.workspace)),
  });
  return {
    id: 'specs', label: 'Specs', none: 'No specs yet.',
    rows: (query, limit) => find(specs.value, query, limit, (s) => ({ name: nameOf(s), text: [s.path] })).map(row),
    total: () => specs.value.length,
    loading: () => store.loading && !store.tree.length,
    error: () => (store.tree.length ? '' : store.error),
  };
}

export function useArtifactSource(now: number): PaletteSource {
  const router = useRouter();
  const list = useResource(loadArtifacts);
  const files = computed(() => list.data.value ?? []);
  // The parts of the pages are only found by their names.
  const pages = computed(() => files.value.filter(isPage));
  const row = (file: ArtifactInfo): PaletteRow => ({
    id: `artifact-${file.path}`, title: file.path, icon: 'artifacts', context: ago(file.modified, now),
    run: () => router.push({ path: '/artifacts', query: { file: file.path } }),
  });
  return {
    id: 'artifacts', label: 'Artifacts', none: 'No artifacts yet.',
    rows: (query, limit) => find(query ? files.value : pages.value, query, limit, (f) => ({ name: f.path })).map(row),
    total: () => pages.value.length,
    loading: () => list.loading.value && !list.data.value,
    error: () => list.error.value,
  };
}

export function useDocSource(foundByServer: Ref<DocSearchHit[]>): PaletteSource {
  const router = useRouter();
  const row = (slug: string, title: string, snippet?: string): PaletteRow => ({
    id: `doc-${slug}`, title, icon: 'docs', context: docIndex.find((d) => d.slug === slug)?.section, snippet,
    run: () => router.push(`/docs/${slug}`),
  });
  return {
    id: 'docs', label: 'Docs', none: 'No docs.',
    rows(query, limit) {
      // The server knows the titles as well, so its answer takes the place of what was found here.
      if (foundByServer.value.length) {
        const byName = (title: string) => title.toLowerCase().includes(query.toLowerCase());
        return foundByServer.value.slice(0, limit).map((d) => row(d.slug, d.title, byName(d.title) ? undefined : d.snippet));
      }
      return find(docIndex, query, limit, (d) => ({ name: d.title })).map((d) => row(d.slug, d.title));
    },
    total: () => docIndex.length,
    loading: () => false,
    error: () => '',
  };
}
