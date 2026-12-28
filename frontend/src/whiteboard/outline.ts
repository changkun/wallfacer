// What a drawing says, in words: the texts by the shape that they are in, and
// the arrows by what they connect. An agent gets it beside the picture, because
// not every model reads pictures, and none reads small letters well.

/** What is needed of a shape. */
export interface Drawn {
  id: string;
  type: string;
  x: number;
  y: number;
  width: number;
  height: number;
  text?: string;
  containerId?: string | null;
  groupIds?: readonly string[];
  points?: readonly (readonly [number, number])[];
  startBinding?: { elementId: string } | null;
  endBinding?: { elementId: string } | null;
  startArrowhead?: string | null;
  endArrowhead?: string | null;
  name?: string | null;
}

/** How far from a shape an arrow can end and still mean it. */
const NEAR = 24;

const isArrow = (s: Drawn) => s.type === 'arrow';
const isFrame = (s: Drawn) => s.type === 'frame' || s.type === 'magicframe';
/** What a text can stand in. A closed line has a size as well. */
const holds = (s: Drawn) => ['rectangle', 'ellipse', 'diamond', 'image', 'line'].includes(s.type);
const area = (s: Drawn) => s.width * s.height;
const smallest = (shapes: Drawn[]): Drawn | undefined => shapes.sort((a, b) => area(a) - area(b))[0];
const oneLine = (text: string) => text.trim().split(/\s*\n\s*/).join(' ');
const inOrder = (a: Drawn, b: Drawn) => a.y - b.y || a.x - b.x;

const around = (s: Drawn, x: number, y: number, room = 0) =>
  x >= s.x - room && x <= s.x + s.width + room && y >= s.y - room && y <= s.y + s.height + room;

export function outline(name: string, drawn: readonly Drawn[]): string {
  const byId = new Map(drawn.map((s) => [s.id, s]));
  const texts = drawn.filter((s) => s.type === 'text' && s.text?.trim()).sort(inOrder);

  /** What a text belongs to: the shape or arrow that has it, its group, or the smallest shape around it. */
  function ownerOf(text: Drawn): string {
    if (text.containerId && byId.has(text.containerId)) return ownerOfShape(byId.get(text.containerId)!);
    if (text.groupIds?.length) return `group ${text.groupIds.at(-1)}`;
    const [x, y] = [text.x + text.width / 2, text.y + text.height / 2];
    const place = smallest(drawn.filter((s) => holds(s) && around(s, x, y)));
    return place ? ownerOfShape(place) : text.id;
  }
  const ownerOfShape = (s: Drawn): string => (s.groupIds?.length ? `group ${s.groupIds.at(-1)}` : s.id);

  const said = new Map<string, string[]>();
  for (const text of texts) {
    const owner = ownerOf(text);
    said.set(owner, [...said.get(owner) ?? [], oneLine(text.text!)]);
  }
  /** What to call the thing at the end of an arrow. */
  function called(s: Drawn | undefined): string {
    if (!s) return 'nothing';
    const owner = s.type === 'text' ? ownerOf(s) : ownerOfShape(s);
    return said.get(owner)?.[0] ?? `a shape without a name`;
  }
  function endOf(arrow: Drawn, binding: Drawn['startBinding'], point: readonly [number, number] | undefined): Drawn | undefined {
    if (binding && byId.has(binding.elementId)) return byId.get(binding.elementId);
    if (!point) return undefined;
    const [x, y] = [arrow.x + point[0], arrow.y + point[1]];
    return smallest(drawn.filter((s) => (holds(s) || s.type === 'text') && around(s, x, y, NEAR)));
  }

  const arrows = drawn.filter(isArrow);
  const onArrows = new Set(arrows.map((a) => ownerOfShape(a)));
  const things = [...said].filter(([owner]) => !onArrows.has(owner)).map(([, [first, ...more]]) => `- ${first}${more.length ? `: ${more.join('; ')}` : ''}`);
  const links = arrows.map((a) => {
    const [from, to] = [called(endOf(a, a.startBinding, a.points?.[0])), called(endOf(a, a.endBinding, a.points?.at(-1)))];
    const word = said.get(ownerOfShape(a))?.join('; ');
    const sign = a.startArrowhead && a.endArrowhead ? '↔' : a.startArrowhead ? '←' : '→';
    return `- ${from} ${sign} ${to}${word ? `: ${word}` : ''}`;
  });
  const frames = drawn.filter((s) => isFrame(s) && s.name).sort(inOrder).map((s) => `- ${s.name}`);

  const part = (title: string, lines: string[]) => (lines.length ? ['', `## ${title}`, '', ...lines] : []);
  return [`# ${name}`, ...part('Frames', frames), ...part('What is written in it', things), ...part('Arrows', links), ''].join('\n');
}
