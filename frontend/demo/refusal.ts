import type { Given } from './transport';

/** Thrown by a route that says no. The console shows the message where it shows every refusal. */
export class Refusal extends Error {
  constructor(readonly status: number, readonly code: string, message: string) { super(message); }

  given(): Given {
    return { status: this.status, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ error: { code: this.code, message: this.message } }) };
  }
}

/** Said where a link leads nowhere, see outside.ts. */
export const MADE_UP = 'This page is made up for the example.';
export const notInDemo = () => new Refusal(403, 'demo', 'The demo cannot do this. Install Wallfacer to try it.');
export const notFound = () => new Refusal(404, 'not_found', 'The demo does not have this.');
