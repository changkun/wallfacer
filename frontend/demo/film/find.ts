// Finds the controls of the console by the names that a person reads, in the language of the page.
import { t } from '../../src/i18n';
import { type Find, isSeen } from './stage';

const PRESSED = 'button, a[href], [role="tab"], [role="switch"], [role="menuitem"], [role="option"], summary';

const nameOf = (el: Element) => (el.getAttribute('aria-label') ?? el.textContent ?? '').replace(/\s+/g, ' ').trim();
const first = (what: string, within: string, is: (el: Element) => boolean) => {
  for (const place of [...document.querySelectorAll(within)].filter(isSeen)) {
    const found = [...place.querySelectorAll(what)].find((el) => isSeen(el) && is(el));
    if (found) return found;
  }
  return undefined;
};
const finds = (what: string, find: () => Element | undefined): Find => Object.assign(find, { what });

/** The control with this name, in a part of the page if one is given. */
export const control = (name: string, within = 'body') => finds(`${name} in ${within}`, () => first(PRESSED, within, (el) => nameOf(el) === name));
/** The one whose name begins with this. */
export const controlFrom = (name: string, within = 'body') => finds(`${name}… in ${within}`, () => first(PRESSED, within, (el) => nameOf(el).startsWith(name)));
/** What the menu at the end of the bar of a phone has, and what the bar at its foot has under "More". */
export const MORE_ACTIONS = control(t('More actions'));
export const MORE_PAGES = controlFrom(t('More'), '.bottom-bar');
/** What a style names. */
export const part = (what: string, within = 'body') => finds(`${what} in ${within}`, () => first(what, within, () => true));
/** On a phone, the way back from what is open over a page. */
export const BACK = part('.topbar__over');
/** The one of several that has this text. */
export const partWith = (what: string, text: string) => finds(`${what} with ${text}`, () => first(what, 'body', (el) => !!el.textContent?.includes(text)));
/** What a style names in it. */
export const partOf = (what: string, text: string, inner: string) => finds(`${inner} of ${what} with ${text}`, () => partWith(what, text)()?.querySelector(inner) ?? undefined);
/** The field with this name, into which one writes. */
export const field = (name: string) => finds(`the field ${name}`, () => first('[role="textbox"]', 'body', (el) => el.getAttribute('aria-label') === name));
