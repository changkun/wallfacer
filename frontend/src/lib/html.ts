// Escapes the five characters that can break out of HTML text or an attribute
// value. Quotes are safe in text content and not in an attribute, and no caller
// has to tell the two apart.
export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}
