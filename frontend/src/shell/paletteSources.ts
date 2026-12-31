// The projects, chats, specs, files, artifacts, agents, notes, events and docs in the search. The chats, the agents, the
// artifacts and the names of the files are loaded when it opens, the specs when they are not there yet, and notes
// and events are what the server finds.
import { computed, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import { ownAgents, useDefinitions } from '../agents/definitions';
import type { CalendarEvent, ChatSession, Project } from '../api/types';
import type { DocSearchHit } from '../api/types.gen';
import { newestFirst } from '../chat/chatList';
import { useChatStore } from '../chat/chats';
import { docIndex } from '../docs/docIndex';
import { fileIcon } from '../files/fileIcon';
import { bestNames, loadFileNames, placesOf } from '../files/fileNames';
import { usePagesStore } from '../files/pages';
import { ago, date, instant } from '../lib/format';
import { agentLink, artifactLink, chatLink, eventLink, fileLink, noteLink, projectLink, workflowLink } from '../lib/links';
import { basename, parentOf } from '../lib/paths';
import { plainText } from '../lib/plainText';
import { placeOf } from '../lib/wordPlace';
import type { Entry as Note } from '../notes/server';
import { nameOf } from '../plan/specStatus';
import { useSpecLink } from '../plan/useSpecLink';
import { hueOfProject, useProjectsStore } from '../projects/projects';
import { eventTitle, eventWhen } from '../schedule/entries';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore, type Spec } from '../stores/specs';
import { useResource } from '../ui/resource';
import { beside, find, type PaletteRow, type PaletteSource } from './palette';
import type { Answer } from './useServerSearch';
import { t } from '../i18n';

export function useChatSource(now: number) {
  const router = useRouter();
  const store = useChatStore();
  // The list is kept up to date only while a chat is on the screen.
  if (!store.list.loading.value) void store.list.reload();

  const chats = computed(() => newestFirst(store.chats));
  const open = (chat: ChatSession) => router.push(chatLink(chat.id, chat.project));
  const answers = (chat: ChatSession) => store.isAnswering(chat.id);
  const row = (chat: ChatSession): PaletteRow => {
    const answering = answers(chat);
    return {
      id: `chat-${chat.id}`, title: store.nameOf(chat.id), icon: 'chat', state: answering ? 'run' : undefined,
      context: answering ? t('Answering') : ago(chat.updated, now), run: () => open(chat),
    };
  };
  const source: PaletteSource = {
    id: 'chats', label: t('Chats'), none: t('No chats yet.'),
    rows: (query, limit) => find(chats.value, query, limit, (c) => ({ name: store.nameOf(c.id) })).map(row),
    total: () => chats.value.length,
    loading: () => store.list.loading.value && !store.list.data.value,
    error: () => (store.list.data.value ? '' : store.list.error.value),
  };
  return { source, chats, row, answers };
}

export function useProjectSource(): PaletteSource {
  const router = useRouter();
  const projects = useProjectsStore();
  const row = ({ id, name, closed }: Project): PaletteRow => ({
    id: `project-${id}`, title: name, icon: 'folder', mark: { name, hue: hueOfProject(id) }, context: closed ? t('Closed') : undefined, run: () => router.push(projectLink(id)),
  });
  return {
    id: 'projects', label: t('Projects'), none: t('No projects yet.'),
    rows: (query, limit) => find([...projects.open, ...projects.closed], query, limit, (p) => ({ name: p.name })).map(row),
    total: () => projects.all.length,
    loading: () => false,
    error: () => '',
  };
}

export function useSpecSource(): PaletteSource {
  const router = useRouter();
  const store = useSpecStore();
  const link = useSpecLink();
  if (!store.tree.length) void store.fetchTree();

  const specs = computed(() => [...store.tree].sort((a, b) => (instant(b.spec.updated) || 0) - (instant(a.spec.updated) || 0)));
  const row = (spec: Spec): PaletteRow => ({
    id: `spec-${spec.workspace}-${spec.path}`, title: nameOf(spec), icon: 'plan',
    context: spec.spec.status === 'archived' ? [t('Archived'), spec.path].join(' · ') : spec.path,
    run: () => router.push(link(spec.path, spec.workspace)),
  });
  return {
    id: 'specs', label: t('Specs'), none: t('No specs yet.'),
    rows: (query, limit) => find(specs.value, query, limit, (s) => ({ name: nameOf(s), text: [s.path] })).map(row),
    total: () => specs.value.length,
    loading: () => store.loading && !store.tree.length,
    error: () => (store.tree.length ? '' : store.error),
  };
}

export function useFileSource(): PaletteSource {
  const router = useRouter();
  const workspace = useOpenWorkspaceStore();
  const list = useResource(loadFileNames);
  const names = computed(() => list.data.value ?? []);
  const rowsOf = (name: string): PaletteRow[] => placesOf(name, workspace.folders).map(({ path }) => ({
    id: `file-${path}`, title: basename(name), icon: fileIcon(name), context: parentOf(name), run: () => router.push(fileLink(path)),
  }));
  return {
    id: 'files', label: t('Files'), none: t('No files yet.'),
    rows: (query, limit) => bestNames(names.value, query, limit).flatMap(rowsOf),
    total: () => names.value.length,
    loading: () => list.loading.value && !list.data.value,
    error: () => list.error.value,
  };
}

export function useArtifactSource(now: number): PaletteSource {
  const router = useRouter();
  const pages = usePagesStore();
  const { list } = pages;
  if (!list.loading.value) void list.reload();
  return {
    id: 'artifacts', label: t('Artifacts'), none: t('No artifacts yet.'),
    rows: (query, limit) => find(pages.pages, query, limit, (page) => ({ name: pages.nameOf(page) })).map((page): PaletteRow => ({
      id: `artifact-${page.path}`, title: pages.nameOf(page), icon: 'artifacts', context: ago(page.modified, now), run: () => router.push(artifactLink(pages.pathOf(page))),
    })),
    total: () => pages.pages.length,
    loading: () => list.loading.value && !list.data.value,
    error: () => (list.data.value ? '' : list.error.value),
  };
}

export function useAgentSource(): PaletteSource {
  const router = useRouter();
  const list = useDefinitions();
  const all = computed(() => [
    ...(list.data.value?.flows ?? []).map((f) => ({ id: `workflow-${f.slug}`, name: f.name, about: f.description, context: t('Workflow'), to: workflowLink(f.slug) })),
    ...ownAgents(list.data.value?.agents ?? []).map((a) => ({ id: `agent-${a.slug}`, name: a.title, about: a.description, context: t('Agent'), to: agentLink(a.slug) })),
  ]);
  return {
    id: 'agents', label: t('Agents'), none: t('No agents yet.'),
    rows: (query, limit) => find(all.value, query, limit, (one) => ({ name: one.name, text: [one.about ?? ''] })).map((one): PaletteRow => ({
      id: one.id, title: one.name, icon: 'graph', context: one.context, snippet: beside(one.name, [one.about ?? ''], query), run: () => router.push(one.to),
    })),
    total: () => all.value.length,
    loading: () => list.loading.value && !list.data.value,
    error: () => list.error.value,
  };
}

/** The things of a type that only the server knows, in its order. */
function foundThere<T>(answer: Answer<T>, query: () => string, row: (thing: T, query: string) => PaletteRow): Omit<PaletteSource, 'id' | 'label' | 'none'> {
  return {
    rows: (text, limit) => answer.found.value.slice(0, limit).map((thing) => row(thing, text)),
    total: () => answer.found.value.length,
    // While there is a text, the panel says how the search of the server goes.
    loading: () => !query() && answer.state.value === 'asking',
    error: () => (query() ? '' : answer.error.value),
  };
}

export function useNoteSource(answer: Answer<Note>, query: () => string, now: number): PaletteSource {
  const router = useRouter();
  const row = (note: Note, text: string): PaletteRow => {
    const about = plainText(note.about);
    return {
      id: `note-${note.id}`, title: note.name, icon: 'notes', context: date(note.at, now),
      // What was found can be far down in the note, or in its transcript.
      snippet: beside(note.name, [note.people.join(', '), about], text) ?? about,
      run: () => router.push(noteLink(note.id)),
    };
  };
  return { id: 'notes', label: t('Notes'), none: t('No notes yet.'), ...foundThere(answer, query, row) };
}

export function useEventSource(answer: Answer<CalendarEvent>, query: () => string, now: number): PaletteSource {
  const router = useRouter();
  const row = (event: CalendarEvent, text: string): PaletteRow => {
    const people = (event.people ?? []).filter((p) => !p.me).map((p) => [p.name, p.email].filter(Boolean).join(' '));
    return {
      id: `event-${event.calendar}-${event.uid}`, title: eventTitle(event), icon: 'calendar', context: eventWhen(event, now),
      snippet: beside(eventTitle(event), [event.place ?? '', ...people], text), run: () => router.push(eventLink(event)),
    };
  };
  return { id: 'events', label: t('Events'), none: t('No events.'), ...foundThere(answer, query, row) };
}

export function useDocSource(foundByServer: Ref<DocSearchHit[]>): PaletteSource {
  const router = useRouter();
  const row = (slug: string, title: string, snippet?: string): PaletteRow => ({
    id: `doc-${slug}`, title, icon: 'docs', context: docIndex.find((d) => d.slug === slug)?.section, snippet,
    run: () => router.push(`/docs/${slug}`),
  });
  return {
    id: 'docs', label: t('Docs'), none: t('No docs.'),
    rows(query, limit) {
      // The server knows the titles as well, so its answer takes the place of what was found here.
      if (foundByServer.value.length) {
        const byName = (title: string) => placeOf(title, query.toLowerCase()) >= 0;
        return foundByServer.value.slice(0, limit).map((d) => row(d.slug, d.title, byName(d.title) ? undefined : d.snippet));
      }
      return find(docIndex, query, limit, (d) => ({ name: d.title })).map((d) => row(d.slug, d.title));
    },
    total: () => docIndex.length,
    loading: () => false,
    error: () => '',
  };
}
