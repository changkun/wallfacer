import NotesPage from '../src/notes/NotesPage.vue';
import type { Entry, Note, Proposal } from '../src/notes/server';
import ConfirmDialog from '../src/ui/ConfirmDialog.vue';

/** A note as the server sends it. */
export const aNote = (over: Partial<Note> = {}): Note => ({
  id: '2026-12-21-planning', title: 'Planning', name: over.title ?? 'Planning', text: 'Ship it.', version: 'v1', transcript: false, at: '2026-12-21T10:00:00Z',
  people: [], write_up: { state: '' }, proposals: [], ...over,
});

export const anEntry = (over: Partial<Entry> = {}): Entry => ({
  id: '2026-12-21-planning', name: 'Planning', at: '2026-12-21T10:00:00Z', people: [], about: 'Ship it.', state: '', open: 0, ...over,
});

export const aProposal = (over: Partial<Proposal> = {}): Proposal => ({
  id: 'p1', kind: 'task', title: 'Add a search', prompt: 'Add a search to the **list**.', source: 'We need a search.', found: true, ...over,
});

/** The page with the questions that it asks, which the frame shows for every page. */
export const NotesWithQuestions = { components: { NotesPage, ConfirmDialog }, template: '<NotesPage /><ConfirmDialog />' };
