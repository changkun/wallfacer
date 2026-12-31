// What the browser loads by itself: pictures, sound, and what a link leads to. The console names
// them by their address on the server, and the browser would ask the network for it before
// anything could be said about that. So the address is changed where it is set.
import { fromServer } from '../src/i18n';
import { useToastStore } from '../src/ui/toast';
import { nameOf, pictureFile } from './address';
import { addressOfPicture } from './answers';
import { noteMissing } from './missing';
import { pageOutside } from './outside';
import { MADE_UP } from './refusal';
import { isOfServer } from './transport';

const guide = import.meta.glob<string>('../../docs/guide/**/images/*.png', { import: 'default', query: '?url', eager: true });
const NOTHING = 'data:,';

/** Where the demo has a page that agents made for a person, or ''. Its files name each other, so they keep their folder. */
const pageAt = ({ pathname }: URL) => (pathname.startsWith('/page/') ? new URL(`.${pathname}`, location.href).href : '');

/** Where the demo has what the console names by this address. */
export function mediaAt(address: string): string {
  const url = new URL(address, location.href);
  if (!isOfServer(url)) return address;
  const page = pageAt(url);
  if (page) return page;
  const name = nameOf(url.pathname, new URLSearchParams());
  const found = name.startsWith('/api/docs-asset/')
    ? guide[`../../docs/${name.slice('/api/docs-asset/'.length)}`]
    : addressOfPicture(pictureFile(name));
  if (!found) noteMissing(`GET ${name}`);
  return found ?? NOTHING;
}

/** A text for the page, which Vue hands over as an object where the browser has one for it. */
const isText = (value: unknown) => typeof value === 'string' || Object.prototype.toString.call(value) === '[object TrustedHTML]';

function changeProperty(on: object, name: string, change: (value: string) => string) {
  const { get, set, ...rest } = Object.getOwnPropertyDescriptor(on, name)!;
  Object.defineProperty(on, name, { ...rest, get, set(this: unknown, value: unknown) { set!.call(this, isText(value) ? change(String(value)) : value); } });
}

const inHTML = (html: string) => (html.includes('src="/api/')
  ? html.replace(/(\ssrc=")(\/api\/[^"]*)/g, (_, before: string, address: string) => before + mediaAt(address.replaceAll('&amp;', '&')))
  : html);

/** Gives a file of the server to the person, as the browser does with a link to one. */
async function hand(link: HTMLAnchorElement) {
  const answer = await fetch(link.href);
  if (!answer.ok) return;
  const address = URL.createObjectURL(await answer.blob());
  const copy = Object.assign(document.createElement('a'), { href: address, download: link.download || link.textContent?.trim() || 'file' });
  press.call(copy);
  setTimeout(() => URL.revokeObjectURL(address), 1000);
}
const press = HTMLAnchorElement.prototype.click;

export function replaceMedia() {
  for (const element of [HTMLImageElement, HTMLMediaElement, HTMLSourceElement, HTMLIFrameElement]) changeProperty(element.prototype, 'src', mediaAt);
  changeProperty(Element.prototype, 'innerHTML', inHTML);
  const set = Element.prototype.setAttribute;
  Element.prototype.setAttribute = function setAttribute(name, value) {
    set.call(this, name, name === 'src' && /^(img|audio|video|source|iframe)$/i.test(this.tagName) ? mediaAt(value) : value);
  };

  // A link made by a script, which no page has, so that nothing else hears of it.
  HTMLAnchorElement.prototype.click = function click() {
    const url = new URL(this.href, location.href);
    if (pageAt(url)) this.href = pageAt(url);
    if (isOfServer(new URL(this.href))) void hand(this);
    else press.call(this);
  };
  document.addEventListener('click', (e) => {
    const link = e.target instanceof Element ? e.target.closest<HTMLAnchorElement>('a[href]') : null;
    if (!link) return;
    const url = new URL(link.href, location.href);
    if (isOfServer(url)) {
      e.preventDefault();
      void hand(link);
    } else if (url.origin !== location.origin && /^https?:$/.test(url.protocol)) {
      const page = pageOutside(url.href);
      if (!page) {
        e.preventDefault();
        useToastStore().push(fromServer(MADE_UP));
        return;
      }
      link.href = page;
      // Another website does not open inside the window.
      link.target = '_blank';
      link.rel = 'noopener';
    }
  }, true);
}
