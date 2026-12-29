// The chips of tasks and specs in a field. The text holds the link, and what the field shows in
// its place is one thing for the cursor: it steps over it, and one key deletes it.
import { Facet, type EditorState } from '@codemirror/state';
import { WidgetType } from '@codemirror/view';
import { namedBy, type Named } from '../../lib/named';

/** A place of the editor in which the field draws a chip. */
export interface ChipPlace { id: number; el: HTMLElement; named: Named; words: string }

/** Those of a field. Without them a link that names something looks like any other. */
export const chipPlaces = Facet.define<Map<HTMLElement, ChipPlace>, Map<HTMLElement, ChipPlace> | null>({ combine: (all) => all[0] ?? null });

let made = 0;

class ChipWidget extends WidgetType {
  constructor(readonly places: Map<HTMLElement, ChipPlace>, readonly address: string, readonly words: string) { super(); }
  override eq(other: ChipWidget) { return other.address === this.address && other.words === this.words; }
  toDOM() {
    const el = document.createElement('span');
    // The editor is in the middle of its own work here. The field draws after it.
    this.places.set(el, { id: ++made, el, named: namedBy(this.address)!, words: this.words });
    return el;
  }
  override destroy(el: HTMLElement) { this.places.delete(el); }
  override ignoreEvent() { return false; }
}

/** What is shown in place of a link with these words and this address, when it names something. */
export function chipFor(state: EditorState, words: string, url: string): WidgetType | null {
  const places = state.facet(chipPlaces);
  const address = url.replace(/^<(.*)>$/, '$1');
  return places && namedBy(address) ? new ChipWidget(places, address, words.replace(/\\([\\[\]`<])/g, '$1')) : null;
}
