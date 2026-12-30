// The browser itself holds the demo to its folder. What the stand-in has overlooked is
// refused by the browser then, and noted.
import { noteLeft } from './missing';

const here = new URL('.', location.href).href;
const POLICY = [
  `default-src ${here}`, `script-src ${here} 'unsafe-inline'`, `style-src ${here} 'unsafe-inline'`, `img-src ${here} data: blob:`, `media-src ${here} data: blob:`, `font-src ${here} data:`,
  `connect-src ${here} ${here.replace(/^http/, 'ws')} data: blob:`, `worker-src ${here} blob:`, `frame-src ${here} blob: data:`, "form-action 'none'", "base-uri 'none'",
].join('; ');

export function hold() {
  document.addEventListener('securitypolicyviolation', (e) => noteLeft(`${e.effectiveDirective} ${e.blockedURI}`));
  document.head.append(Object.assign(document.createElement('meta'), { httpEquiv: 'Content-Security-Policy', content: POLICY }));
}
