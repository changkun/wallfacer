// What the demo should have had and did not. The test in the browser reads these lists, and
// somebody who works on the demo sees them in the console of the browser.

interface Missing {
  /** Asked for, and neither recorded nor made. */
  asked: string[];
  /** Would have left the window. */
  left: string[];
}

declare global {
  interface Window { __WALLFACER_DEMO__?: Missing }
}

const missing: Missing = { asked: [], left: [] };
window.__WALLFACER_DEMO__ = missing;

const note = (list: string[], what: string, says: string) => {
  if (list.includes(what)) return;
  list.push(what);
  console.error(`${says}: ${what}`);
};

export const noteMissing = (what: string) => note(missing.asked, what, 'The demo has no answer');
export const noteLeft = (address: string) => note(missing.left, address, 'The demo must not ask the network');
