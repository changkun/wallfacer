// What the stand-in for the server may say: what the route that a call goes to gives. So no
// test passes with an answer that the server never makes.
import type { OtherRoute, Routes } from '../src/api/routes.gen';
import type { AnswerOf } from '../src/stores/call';

/** What the server answers when it refuses. */
export class Refusal {
  constructor(public status: number, public message: string, public code = 'failed', public details: Record<string, unknown> = {}) {}
}

/** An answer that has headers of its own, such as the version of a file. */
export class WithHeaders<T> {
  constructor(public answer: T, public headers: Record<string, string>) {}
}

type AnyRoute = keyof Routes | OtherRoute;

type Split<Address extends string> = Address extends `${infer Part}/${infer Rest}` ? [Part, ...Split<Rest>] : [Address];

/** Whether an address, in its parts, is one of a route. A part of the route in braces is any, and one with dots is all that follows. */
type Fits<Address, Of> =
  Of extends [infer Part, ...infer Parts]
    ? Part extends `{${string}...}` ? true
      : Address extends [infer First, ...infer Rest] ? (First extends Part ? true : Part extends `{${string}}` ? true : false) extends true ? Fits<Rest, Parts> : false : false
    : Address extends [] ? true : false;

/** The routes by their method and the first part of their address, among which that of a call is looked for. */
type Begin<Address extends string> = Address extends `${infer Method} /${infer First}/${string}` ? `${Method} /${First}/` : Address;
type Beginning = { [R in AnyRoute as Begin<R>]: R };
type Parts = { [R in AnyRoute]: Split<R> };
type Among<Call extends string, Few extends AnyRoute> = { [R in Few]: Fits<Split<Call>, Parts[R]> extends true ? R : never }[Few];

type RouteOf<Call extends string> =
  Call extends AnyRoute ? Call
    // The open workspace itself, whose address is empty.
    : Call extends `${infer Method} /` ? `${Method} ` & AnyRoute
    : Call extends `${infer Method} /api/o/${string}/w/${infer Rest}` ? RouteOf<`${Method} /${Rest extends `${string}/${infer Path}` ? Path : ''}`>
      : Begin<Call> extends keyof Beginning ? Among<Call, Beginning[Begin<Call>]> : never;

/** An answer with as much of it as a test is about. What is there has to be right. */
type Some<T> = T extends readonly (infer One)[] ? Some<One>[] : T extends object ? { [K in keyof T]?: Some<T[K]> } : T;

/** What a route gives as JSON. One that can answer with nothing needs no value. */
type Given<R> = R extends keyof Routes ? Some<Exclude<AnswerOf<R>, string>> | (null extends AnswerOf<R> ? void : never) : never;

/** What the server can say to a call. A text, a stream and an answer that is broken on purpose are a Response. */
export type Said<R> = Given<R> | WithHeaders<Given<R>> | Refusal | Response;

type NoRoute = 'no route of the server has this address';

/** A call to an address that the server has. One that is put together while the test runs is not checked. */
export type Asked<Call extends string> = string extends Call ? Call : [RouteOf<Call>] extends [never] ? NoRoute : Call;

/** What a test gives for a call: an answer, or a function that makes it from what was asked, now or later. */
export type Answer<R> =
  [R] extends [never] ? NoRoute
    : Said<R> | ((body: never, url: URL) => Said<R> | Promise<Said<R>>);

/**
 * Answers by "METHOD /path". The parts of an address in braces are any when a test leaves them
 * so. Without NoInfer the compiler looks for Call in the answers of every route, for each
 * function that hands answers on, and takes half as long again.
 */
export type Answers<Call extends string> = { [C in Call]: NoInfer<Answer<RouteOf<C>>> };

/** Answers with others that take their place where a call is in both. */
export const together = <Call extends string, Other extends string = never>(usual: Answers<Call>, instead?: Answers<Other>) =>
  ({ ...usual, ...instead }) as Answers<Call | Other>;

/** The address in answers that is that of a call: the call itself, or a route whose braces it fits. */
export const addressOf = (call: string, answers: object) =>
  (call in answers ? call : Object.keys(answers).find((address) => address.includes('{') && fits(call, address)));
const fits = (call: string, address: string) => new RegExp(`^${address.replace(/\{\w+\.\.\.\}/, '.+').replace(/\{\w+\}/g, '[^/]+')}$`).test(call);
