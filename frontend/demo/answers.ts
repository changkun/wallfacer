// The recording of what the real server said. `make demo-answers` writes it.
import type { AnswerOf, Route } from '../src/stores/call';
import { partOf } from './address';
import { readTimes } from './clock';

export interface Recorded {
  /** 200, unless something else is said. */
  status?: number;
  headers?: Record<string, string>;
  json?: unknown;
  text?: string;
  /** The name of a file in recording/pictures. */
  picture?: string;
  /** What a stream said, and whether it ended there. */
  stream?: string;
  ended?: boolean;
}
type Part = Record<string, Recorded>;

const files = import.meta.glob<Part>('./recording/*.json', { import: 'default' });
const pictures = import.meta.glob<string>('./recording/pictures/*', { import: 'default', query: '?url', eager: true });

/** When the demo was opened. All times of the recording are counted from here. */
export const OPENED = new Date();

const parts = new Map<string, Promise<Part>>();

async function read(part: string): Promise<Part> {
  const file = files[`./recording/${part}.json`];
  return file ? readTimes(await file(), OPENED) as Part : {};
}

/** The answer with this name, see address.ts. */
export async function recorded(name: string): Promise<Recorded | undefined> {
  const part = partOf(name);
  let asked = parts.get(part);
  if (!asked) parts.set(part, asked = read(part));
  return (await asked)[name];
}

/** What the server said on a route, at an address without anything that has a name in it. */
export async function answerTo<R extends Route>(_route: R, name: string): Promise<AnswerOf<R>> {
  const answer = await recorded(name);
  if (answer?.json === undefined) throw new Error(`the recording has no ${name}`);
  // A copy, because the state of the demo changes what it holds.
  return structuredClone(answer.json) as AnswerOf<R>;
}

export const addressOfPicture = (file: string) => pictures[`./recording/pictures/${file}`];
