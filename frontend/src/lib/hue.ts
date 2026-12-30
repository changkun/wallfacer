// The color of something that people name, such as a workspace or a tag. The
// name decides, so it is the same on every screen and in every browser and has to
// be stored nowhere. Two names can share one; it helps the eye and tells nothing
// that the name does not.

/** All of them, for what has a fixed one. */
export const HUES = ['var(--hue-1)', 'var(--hue-2)', 'var(--hue-3)', 'var(--hue-4)', 'var(--hue-5)', 'var(--hue-6)'] as const;

export function hueOf(name: string, among: readonly string[] = HUES): string {
  let sum = 2166136261;
  for (const c of name.trim().toLowerCase()) sum = Math.imul(sum ^ c.codePointAt(0)!, 16777619);
  return among[((sum ^ (sum >>> 15)) >>> 0) % among.length];
}
