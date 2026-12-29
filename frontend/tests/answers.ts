// What the stand-in for the server says, and to which call.

/** What the server answers when it refuses. */
export class Refusal {
  constructor(public status: number, public message: string, public code = 'failed', public details: Record<string, unknown> = {}) {}
}

/** An answer that has headers of its own, such as the version of a file. */
export class WithHeaders<T> {
  constructor(public answer: T, public headers: Record<string, string>) {}
}

/** What the server says to a call. */
export type Said<_Route = unknown> = unknown;

/** What a test gives for a call: an answer, or a function that makes it from what was asked, now or later. */
export type Answer<_Call extends string = string> = Said | ((body: never, url: URL) => Said);

/** Answers by "METHOD /path". The parts of an address in braces are any when a test leaves them so. */
export type Answers<Call extends string> = { [C in Call]: Answer };

/** Answers with others that take their place where a call is in both. */
export const together = <Call extends string, Other extends string = never>(usual: Answers<Call>, instead?: Answers<Other>) =>
  ({ ...usual, ...instead }) as Answers<Call | Other>;

/** The address in answers that is that of a call: the call itself, or a route whose braces it fits. */
export const addressOf = (call: string, answers: object) =>
  (call in answers ? call : Object.keys(answers).find((address) => address.includes('{') && fits(call, address)));
const fits = (call: string, address: string) => new RegExp(`^${address.replace(/\{\w+\.\.\.\}/, '.+').replace(/\{\w+\}/g, '[^/]+')}$`).test(call);
