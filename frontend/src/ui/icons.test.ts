import { describe, expect, it } from 'vitest';
import { ICONS } from './icons';

describe('icons', () => {
  it.each(Object.entries(ICONS))('%s is well-formed', (_name, markup) => {
    const doc = new DOMParser().parseFromString(`<svg xmlns="http://www.w3.org/2000/svg">${markup}</svg>`, 'image/svg+xml');
    expect(doc.querySelector('parsererror')).toBeNull();
    for (const path of doc.querySelectorAll('path')) expect(path.getAttribute('d')).toMatch(/^M[\d\s.,a-zA-Z-]+$/);
  });
});
