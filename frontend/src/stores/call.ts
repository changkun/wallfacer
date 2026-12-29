// The one way to ask the server for something that is JSON. What a route takes and gives is
// read from the code of its handler (make api-contract), so nobody claims it here.
import { readJSON, request } from '../api/client';
import type { Routes } from '../api/routes.gen';
import { here } from './openWorkspace';

/** A route as the contract names it, such as "GET /tasks/{id}". Without /api/ it is one of the open workspace. */
export type Route = keyof Routes;
export type AnswerOf<R extends Route> = Routes[R]['answer'];
export type BodyOf<R extends Route> = Routes[R] extends { body?: infer B } ? B : never;

/** The names in the braces of an address. */
type Parts<Address> = Address extends `${string}{${infer Name}}${infer Rest}` ? Name | Parts<Rest> : never;

type Query = Record<string, string | number | boolean | undefined>;

/**
 * What a call is given: the parts of its address by their names, and its body when the route
 * reads one. within is a workspace from here(), for a request that is not about the open one.
 */
export type Given<R extends Route> =
  Record<Parts<R>, string | number>
  & ('body' extends keyof Routes[R] ? Pick<Routes[R], 'body'> : { body?: never })
  & { query?: Query; signal?: AbortSignal; within?: string };

/** What stands behind the route in a call, which can be left out when nothing is needed. */
export type Asked<R extends Route> = object extends Given<R> ? [Given<R>?] : [Given<R>];

/** Asks the server. A refusal, or no answer at all, throws an ApiError. */
export async function call<R extends Route>(route: R, ...[given]: Asked<R>): Promise<AnswerOf<R>> {
  const { body, query, signal, within, ...parts } = (given ?? {}) as { body?: unknown; query?: Query; signal?: AbortSignal; within?: string } & Record<string, string | number>;
  const [method, pattern] = route.split(' ');
  const path = pattern.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(parts[name]));
  const answer = await request(method, (path.startsWith('/api/') ? path : (within ?? here()) + path) + asked(query), {
    headers: { Accept: 'application/json', ...(body !== undefined && { 'Content-Type': 'application/json' }) },
    body: body === undefined ? undefined : JSON.stringify(body), signal,
  });
  return await readJSON(answer, signal) as AnswerOf<R>;
}

/** A query as it stands in an address. What is undefined is left out. */
function asked(query: Query = {}): string {
  const said = new URLSearchParams();
  for (const [name, value] of Object.entries(query)) {
    if (value !== undefined) said.set(name, String(value));
  }
  return said.size ? `?${said}` : '';
}
