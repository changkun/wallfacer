// The notes of the open workspace, as the server has them.
import { api, withAuthToken } from '../api/client';
import type { Full } from '../api/types';
import type { Note as NoteAnswer, NoteEntry, NoteList, NoteProposal, NoteTranscript, PlannedEvent } from '../api/types.gen';
import { endRecording } from '../recording/server';
import { inWorkspace } from '../stores/openWorkspace';

export type Note = Full<NoteAnswer>;
export type Entry = Full<NoteEntry>;
export type Proposal = Full<NoteProposal>;
export type Line = Full<NoteTranscript>['lines'][number];

export interface NewNote { project?: string; title?: string; text?: string; at?: string; transcript?: string }

/** The address of the requests about a note of the workspace that is open now. */
export const addressOf = (id: string) => inWorkspace(`/notes/${encodeURIComponent(id)}`);

export async function listNotes(search: string, signal: AbortSignal): Promise<Entry[]> {
  return (await api<Full<NoteList>>('GET', inWorkspace(`/notes${search && `?${new URLSearchParams({ q: search })}`}`), undefined, signal)).notes;
}
export const createNote = (note: NewNote) => api<Note>('POST', inWorkspace('/notes'), note);
export const readNote = (id: string, signal?: AbortSignal) => api<Note>('GET', addressOf(id), undefined, signal);
export const deleteNote = (id: string) => api('DELETE', addressOf(id));
/** Deletes the note at an address unless there is something in it by now. */
export const deleteIfEmpty = (address: string) => api('DELETE', `${address}?if=empty`);
export const shareNote = (id: string) => api<Note>('POST', `${addressOf(id)}/share`);
export const takeNoteBack = (id: string) => api('DELETE', `${addressOf(id)}/share`);
export async function readTranscript(id: string, signal: AbortSignal): Promise<Line[]> {
  return (await api<Full<NoteTranscript>>('GET', `${addressOf(id)}/transcript`, undefined, signal)).lines;
}
export const addTranscript = (id: string, text: string) => api<Note>('POST', `${addressOf(id)}/transcript`, { text });
export const writeBrief = (id: string) => api<Note>('POST', `${addressOf(id)}/brief`);
/** The note of an event of the schedule, which is made when there is none. */
export const noteOf = ({ calendar, uid, start }: Pick<PlannedEvent, 'calendar' | 'uid' | 'start'>) => api<Note>('POST', inWorkspace('/notes/event'), { calendar, uid, start });

/** The sound of a note as a file that the browser can play. since names the recording that it has now. */
export const soundOf = (note: Note) => withAuthToken(`${addressOf(note.id)}/sound?${new URLSearchParams({ since: note.sound?.since ?? '' })}`);
export const writeDown = (id: string) => api<Note>('POST', `${addressOf(id)}/sound/transcribe`);
export const deleteSound = (id: string) => api<Note>('DELETE', `${addressOf(id)}/sound`);
export const stopRecording = (id: string) => endRecording(addressOf(id));

export const writeUp = (id: string) => api<Note>('POST', `${addressOf(id)}/write-up`);

const proposalAt = (id: string, proposal: string) => `${addressOf(id)}/proposals/${encodeURIComponent(proposal)}`;
export const makeTask = (id: string, proposal: string) => api<Note>('POST', `${proposalAt(id, proposal)}/task`);
export const dismiss = (id: string, proposal: string, dismissed: boolean) => api<Note>('PUT', proposalAt(id, proposal), { dismissed });
