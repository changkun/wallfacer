import type { Plugin } from 'postcss';

/**
 * Makes the look of `:hover` one for pointers. A finger leaves it on what it has pressed until
 * something else is pressed, and there it looks like a state: a button that is chosen, a part
 * that is open. Every rule goes through here, so none of them has to think of it.
 */
export const hoverForPointers: Plugin = {
  postcssPlugin: 'hover-for-pointers',
  Rule(rule, { AtRule }) {
    const around = rule.parent;
    if (!rule.selector.includes(':hover') || (around?.type === 'atrule' && 'params' in around && String(around.params).includes('hover'))) return;
    if (/:is\([^()]*:hover[^()]*,|:is\([^()]*,[^()]*:hover/.test(rule.selector)) {
      throw rule.error('`:hover` stands in a list with other states. Give it a selector of its own, because on a phone it is left out.');
    }
    const hovered = rule.selectors.filter((s) => s.includes(':hover'));
    const others = rule.selectors.filter((s) => !s.includes(':hover'));
    const onlyPointers = new AtRule({ name: 'media', params: '(hover: hover)', source: rule.source });
    onlyPointers.append(rule.clone({ selectors: hovered }));
    if (!others.length) {
      rule.replaceWith(onlyPointers);
      return;
    }
    rule.selectors = others;
    rule.after(onlyPointers);
  },
};
