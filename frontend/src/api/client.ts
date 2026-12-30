import { ref } from 'vue';
import { fromServer, t } from '../i18n';

// ApiError is a failed API call: the HTTP status, the parsed body, the sentence
// to show (message), and the server's stable error code. code is set when the
// body is the error envelope and is '' otherwise; callers branch on it instead
// of matching the message. details is what the envelope says beside the message,
// such as the tasks that stand in the way.
// status is 0 and code 'unreachable' when no answer came at all.
export class ApiError extends Error {
  status: number;
  body: unknown;
  code: string;
  details: Record<string, unknown>;
  constructor(status: number, body: unknown, message: string, code = '') {
    super(message);
    this.status = status;
    this.body = body;
    this.code = code;
    const envelope = (body as { error?: { details?: unknown } } | null)?.error;
    this.details = envelope?.details && typeof envelope.details === 'object' ? envelope.details as Record<string, unknown> : {};
  }
}

/** A sentence of the server with the names that it is about, such as those of files. */
export const naming = (sentence: string, names: unknown): string => (
  Array.isArray(names) && names.length ? t('{0} ({1})', { as: 'names' }, sentence, names.join(t(', '))) : sentence);

/** The error with the names that the server sends beside its sentence. */
export const withNames = (e: unknown, detail: string): unknown => (
  e instanceof ApiError && e.details[detail] ? new Error(naming(e.message, e.details[detail])) : e);

// text returns v trimmed when it is a string, and '' for anything else.
function text(v: unknown): string {
  return typeof v === 'string' ? v.trim() : '';
}

// errorFields reads the message and the code out of a failed response's body.
// Handlers report errors three ways: the envelope
// {"error": {"code", "message", "details"}} (httpjson.WriteError), a flat JSON
// body with a `message` or a string `error` field, and a plain-text body via
// http.Error. Either field is '' when the body does not carry it.
function errorFields(data: unknown): { message: string; code: string } {
  if (typeof data === 'string') return { message: text(data), code: '' };
  if (!data || typeof data !== 'object') return { message: '', code: '' };
  const obj = data as Record<string, unknown>;
  if (obj.error && typeof obj.error === 'object') {
    const envelope = obj.error as Record<string, unknown>;
    return { message: text(envelope.message), code: text(envelope.code) };
  }
  return { message: text(obj.message) || text(obj.error), code: '' };
}

/**
 * The server does not know this browser: it runs on another device than the server, and has
 * no key or no longer. A page that has a key asks again with the next load instead.
 */
export const shutOut = ref(false);

// getServerApiKey reads the local-mode server API key injected into the page.
// It is the single source for the key so callers don't each reach into the
// window global; if auth ever moves off window.__WALLFACER__ only this changes.
export function getServerApiKey(): string {
  if (typeof window !== 'undefined' && window.__WALLFACER__) {
    return window.__WALLFACER__.serverApiKey || '';
  }
  return '';
}

// authHeaders returns the Authorization header for fetch when a server API key
// is configured, or an empty object otherwise.
export function authHeaders(): Record<string, string> {
  const key = getServerApiKey();
  return key ? { Authorization: `Bearer ${key}` } : {};
}

// withAuthToken appends the server API key as a ?token= query parameter, used
// where the browser cannot set an Authorization header: a WebSocket, a picture.
// It is a no-op when no key is configured.
export function withAuthToken(url: string): string {
  const key = getServerApiKey();
  if (!key) return url;
  return url + (url.includes('?') ? '&' : '?') + 'token=' + encodeURIComponent(key);
}

/**
 * Sends a request and gives the answer as it came: the exact text of a file, or the
 * version of it in a header. What is JSON is asked for with stores/call.ts. A refusal,
 * or no answer at all, throws an ApiError.
 */
export async function request(method: string, path: string, init: Omit<RequestInit, 'method'> = {}): Promise<Response> {
  const headers = { ...authHeaders(), ...init.headers as Record<string, string> | undefined };
  let res: Response;
  try {
    res = await fetch(path, { credentials: 'same-origin', ...init, method, headers });
  } catch (e) {
    if (init.signal?.aborted) throw e;
    throw noAnswer();
  }
  if (res.ok) return res;
  const refused = refusal(res.status, await textOf(res, init.signal));
  if (refused.code === 'unauthorized' && !getServerApiKey()) shutOut.value = true;
  throw refused;
}

/** What the server says when it refuses: its own sentence, if it has one, in the language of the console. */
export function refusal(status: number, answer: string): ApiError {
  const data = parsed(answer);
  const { message, code } = errorFields(data);
  return new ApiError(status, data, message ? fromServer(message) : t('The server answered with an error ({0}).', status), code);
}

/** What an answer says in JSON, or null when it is empty. */
export async function readJSON(res: Response, signal?: AbortSignal): Promise<unknown> {
  const answer = await textOf(res, signal);
  if (!answer) return null;
  try {
    return JSON.parse(answer);
  } catch {
    throw new ApiError(res.status, answer, t('The answer cannot be read. Something other than Wallfacer may have given it, such as a page to sign in to the network.'), 'unreadable');
  }
}

const noAnswer = () => new ApiError(0, null, t('Wallfacer does not answer. Check that it is running, then try again.'), 'unreachable');

async function textOf(res: Response, signal?: AbortSignal | null): Promise<string> {
  try {
    return await res.text();
  } catch (e) {
    if (signal?.aborted) throw e;
    throw noAnswer();
  }
}

function parsed(text: string): unknown {
  if (!text) return null;
  try { return JSON.parse(text); } catch { return text; }
}
