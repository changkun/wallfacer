/** Whether this is the console of `wallfacer run`, and not the public site. */
export const isLocal = typeof window !== 'undefined' && window.__WALLFACER__?.mode === 'local';
