// The notes of the open workspace, as the server has them.
import { withAuthToken } from '../api/client';
import type { Note, NoteEntry, NoteProposal, NoteTranscript, PlannedEvent } from '../api/types.gen';
import { call, type BodyOf } from '../stores/call';
import { inWorkspace } from '../stores/openWorkspace';

export type { Note, NoteEntry as Entry, NoteProposal as Proposal };
export type Line = NoteTranscript['lines'][number];
export type NewNote = BodyOf<'POST /notes'>;

export const listNotes = async (search: string, signal: AbortSignal) => (await call('GET /notes', { query: { q: search || undefined }, signal })).notes;
export const createNote = (note: NewNote) => call('POST /notes', { body: note });
export const readNote = (note: string, signal?: AbortSignal) => call('GET /notes/{note}', { note, signal });
export const deleteNote = (note: string) => call('DELETE /notes/{note}', { note });
/** Deletes a note of a workspace unless there is something in it by now. */
export const deleteIfEmpty = (within: string, note: string) => call('DELETE /notes/{note}', { within, note, query: { if: 'empty' } });
export const shareNote = (note: string) => call('POST /notes/{note}/share', { note });
export const takeNoteBack = (note: string) => call('DELETE /notes/{note}/share', { note });
export const readTranscript = async (note: string, signal: AbortSignal) => (await call('GET /notes/{note}/transcript', { note, signal })).lines;
export const addTranscript = (note: string, text: string) => call('POST /notes/{note}/transcript', { note, body: { text } });
export const writeBrief = (note: string) => call('POST /notes/{note}/brief', { note });
/** The note of an event of the schedule, which is made when there is none. */
export const noteOf = ({ calendar, uid, start }: Pick<PlannedEvent, 'calendar' | 'uid' | 'start'>) => call('POST /notes/event', { body: { calendar, uid, start } });

/** The sound of a note as a file that the browser can play. since names the recording that it has now. */
export const soundOf = (note: Note) => withAuthToken(inWorkspace(`/notes/${encodeURIComponent(note.id)}/sound?${new URLSearchParams({ since: note.sound?.since ?? '' })}`));
export const writeDown = (note: string) => call('POST /notes/{note}/sound/transcribe', { note });
export const deleteSound = (note: string) => call('DELETE /notes/{note}/sound', { note });
/** Ends whichever recording of the note goes on. */
export const stopRecording = (note: string) => call('POST /notes/{note}/sound/stop', { note, body: { recording: '' } });

export const writeUp = (note: string) => call('POST /notes/{note}/write-up', { note });
export const makeTask = (note: string, proposal: string) => call('POST /notes/{note}/proposals/{proposal}/task', { note, proposal });
export const dismiss = (note: string, proposal: string, dismissed: boolean) => call('PUT /notes/{note}/proposals/{proposal}', { note, proposal, body: { dismissed } });
