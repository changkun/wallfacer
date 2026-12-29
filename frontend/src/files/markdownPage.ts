// A Markdown file as it is read: what it links to in the repository is opened here, and its
// pictures come from there.
import { renderDocument } from '../lib/markdown';
import { pathIn } from '../lib/paths';

export const isMarkdown = (path: string) => /\.(md|markdown)$/i.test(path);

/** What tools read at the top of a file. As Markdown it would be a line and a heading. */
const FRONT = /^---\r?\n([\s\S]*?\r?\n)---[ \t]*(?:\r?\n|$)/;

/** The file in the folder that an address in a file means, or null for one that leads elsewhere. */
function fileAt(to: string | null, folder: string, path: string): string | null {
  if (!to || /^([a-z][a-z0-9+.-]*:|\/\/|#)/i.test(to)) return null;
  const place = path.slice(folder.length + 1).split(/[\\/]/).map(encodeURIComponent).join('/');
  try {
    return pathIn(folder, decodeURIComponent(new URL(to, `http://files/${place}`).pathname).slice(1));
  } catch { // an address that is written wrong
    return null;
  }
}

/** Its HTML. A link or a picture that is a file of the folder has the path of it in data-file. */
export function markdownPage(text: string, folder: string, path: string): string {
  const doc = new DOMParser().parseFromString(renderDocument(text.replace(FRONT, '```yaml\n$1```\n\n')), 'text/html');
  for (const link of doc.querySelectorAll('a')) {
    const file = fileAt(link.getAttribute('href'), folder, path);
    if (file) link.dataset.file = file;
  }
  for (const picture of doc.querySelectorAll('img')) {
    const file = fileAt(picture.getAttribute('src'), folder, path);
    if (!file) continue;
    picture.dataset.file = file;
    picture.removeAttribute('src'); // the browser would ask the console for it
  }
  // The pictures for a dark system, which the browser would choose by itself.
  for (const other of doc.querySelectorAll('picture > source')) if (fileAt(other.getAttribute('srcset'), folder, path)) other.remove();
  return doc.body.innerHTML;
}
