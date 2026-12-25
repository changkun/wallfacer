import { ApiError } from '../api/client';

/** An error with the names of what is in the way, which the server sends beside its sentence under key. */
export function naming(error: unknown, key: string, name: (what: never) => string): unknown {
  const what = error instanceof ApiError && error.details[key];
  if (!Array.isArray(what) || !what.length) return error;
  return new Error(`${(error as ApiError).message} (${what.map((w) => name(w as never)).join(', ')})`);
}
