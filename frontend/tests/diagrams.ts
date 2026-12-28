// Stands in for the code in the frame that draws diagrams. No script loads in a frame here.
import { onTestFinished } from 'vitest';
import type { Draw, DrawingWindow } from '../src/ui/diagram/frames';

/** Every frame that is made from now on in this test to draw diagrams draws them like this. */
export function drawWith(draw: Draw) {
  const made = new MutationObserver(() => {
    for (const frame of document.querySelectorAll<HTMLIFrameElement>('body > iframe[aria-hidden]')) (frame.contentWindow as DrawingWindow).draw ??= draw;
  });
  made.observe(document.body, { childList: true });
  onTestFinished(() => made.disconnect());
}

/** What the policy of a frame says about a kind of address, for instance img-src. */
export function policyOf(frame: HTMLIFrameElement, kind: string): string | undefined {
  const policy = frame.contentDocument!.querySelector<HTMLMetaElement>('meta[http-equiv="Content-Security-Policy"]')?.content ?? '';
  return policy.split('; ').find((rule) => rule.startsWith(`${kind} `))?.slice(kind.length + 1);
}
