// The requests about the sound of a note. Its address is that of its workspace, which
// need not be the open one: a recording goes on when the person goes somewhere else.
import { api, request } from '../api/client';
import type { Full } from '../api/types';
import type { Note as NoteAnswer, NoteRecording } from '../api/types.gen';

export type Note = Full<NoteAnswer>;
export type Side = 'me' | 'others';

export const beginRecording = (note: string, call: boolean) => api<NoteRecording>('POST', `${note}/sound`, { call });

/** Sends samples that begin at one of the recording. A part that is sent twice does no harm. */
export async function sendSound(note: string, recording: string, side: Side, at: number, samples: Int16Array<ArrayBuffer>): Promise<void> {
  await request('PUT', `${note}/sound/${side}?${new URLSearchParams({ recording, at: String(at) })}`, {
    body: samples, headers: { 'Content-Type': 'application/octet-stream' }, signal: AbortSignal.timeout(30_000),
  });
}

/** Ends a recording: this one, or whichever goes on. */
export const endRecording = (note: string, recording = '') => api<Note>('POST', `${note}/sound/stop`, { recording });
