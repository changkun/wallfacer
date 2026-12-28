// The requests about the sound of a note.
import { request } from '../api/client';
import type { Note } from '../api/types.gen';
import { call } from '../stores/call';

export type { Note };
export type Side = 'me' | 'others';

/** A note with its workspace, which need not be the open one: a recording goes on when the person goes somewhere else. */
export interface NoteAt { note: string; within: string }

export const beginRecording = (at: NoteAt, withCall: boolean) => call('POST /notes/{note}/sound', { ...at, body: { call: withCall } });

/** Sends samples that begin at one of the recording. A part that is sent twice does no harm. */
export async function sendSound({ note, within }: NoteAt, recording: string, side: Side, at: number, samples: Int16Array<ArrayBuffer>): Promise<void> {
  await request('PUT', `${within}/notes/${encodeURIComponent(note)}/sound/${side}?${new URLSearchParams({ recording, at: String(at) })}`, {
    body: samples, headers: { 'Content-Type': 'application/octet-stream' }, signal: AbortSignal.timeout(30_000),
  });
}

export const endRecording = (at: NoteAt, recording: string) => call('POST /notes/{note}/sound/stop', { ...at, body: { recording } });
