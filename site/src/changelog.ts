// The changelog in both languages. The release turns "Unreleased" of CHANGELOG.md into the section
// of the version and knows nothing of the Chinese file, whose text still stands under 未发布 then.
// So the sections of the two belong together by their order, counted from the oldest, and the
// English one has the name.
export interface Section { heading: string; body: string; own: string }

const sections = (source: string) => source.split(/^## /m).slice(1).map((part) => {
  const [heading, ...body] = part.split('\n');
  return { heading: heading.trim(), body: body.join('\n') };
});

/** The sections of the English file, each with the text of `source`. `own` is the heading there. One that is not translated is left out. */
export function sectionsOf(source: string, english: string): Section[] {
  const ours = sections(source).reverse();
  return sections(english).reverse()
    .flatMap(({ heading }, at) => (ours[at] ? [{ heading, body: ours[at].body, own: ours[at].heading }] : []))
    .reverse();
}
