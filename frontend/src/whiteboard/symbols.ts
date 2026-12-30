// The shapes that come with the console, as data: what they are made of, in
// units of the drawing. Those with a word inside say what to write there; the
// others get their name below them.
import type { ExcalidrawElementSkeleton } from '@excalidraw/excalidraw/data/transform';
import { t } from '../i18n';

export type Part = ExcalidrawElementSkeleton;
type Point = [number, number];

export interface Symbol {
  id: string;
  name: string;
  /** Other words to find it by. */
  also?: string;
  /** It has words of its own, so that its name does not stand below it. */
  worded?: boolean;
  parts: Part[];
}

const [BLUE, GREEN, YELLOW, RED, GREY] = ['#a5d8ff', '#b2f2bb', '#ffec99', '#ffc9c9', '#e9ecef'];

const INSIDE = 18;
const box = (x: number, y: number, width: number, height: number, backgroundColor = 'transparent', label = ''): Part => (
  { type: 'rectangle', x, y, width, height, backgroundColor, ...(label && { label: { text: label, fontSize: INSIDE } }) });
const round = (...args: Parameters<typeof box>): Part => ({ ...box(...args), roundness: { type: 3 } } as Part);
const oval = (x: number, y: number, width: number, height: number, backgroundColor = 'transparent', label = ''): Part => (
  { type: 'ellipse', x, y, width, height, backgroundColor, ...(label && { label: { text: label, fontSize: INSIDE } }) });
/** Through some points; one that ends where it began can have a color. */
const line = (points: Point[], backgroundColor = 'transparent'): Part => {
  const [x, y] = points[0];
  return { type: 'line', x, y, points: points.map(([px, py]) => [px - x, py - y]), backgroundColor } as Part;
};
const curve = (...args: Parameters<typeof line>): Part => ({ ...line(...args), roundness: { type: 2 } } as Part);
const arrow = (points: Point[]): Part => ({ ...line(points), type: 'arrow' } as Part);
const words = (x: number, y: number, text: string, fontSize = INSIDE, more = {}): Part => ({ type: 'text', x, y, text, fontSize, ...more });
const centered = (x: number, y: number, text: string): Part => words(x, y, text, INSIDE, { textAlign: 'center', verticalAlign: 'middle' });

/** Points on a circle around the middle of a field of 100, from the top on. */
const around = (count: number, radius: (i: number) => number): Point[] => Array.from({ length: count }, (_, i) => {
  const angle = (i / count) * 2 * Math.PI - Math.PI / 2;
  return [50 + radius(i) * Math.cos(angle), 50 + radius(i) * Math.sin(angle)];
});
const closed = (points: Point[]): Point[] => [...points, points[0]];

const person = (x: number, y: number, color: string): Part[] => [
  curve(([[14, 92], [22, 58], [50, 42], [78, 58], [86, 92], [14, 92]] as Point[]).map(([px, py]) => [x + px * 0.7, y + py * 0.7]), color),
  oval(x + 23, y, 24, 24, color),
];

const SYSTEMS: Symbol[] = [
  { id: 'service', name: t('Service'), also: t('component module api'), parts: [line([[26, 6], [74, 6], [100, 50], [74, 94], [26, 94], [0, 50], [26, 6]], BLUE)] },
  { id: 'server', name: t('Server'), also: t('machine host rack'), parts: [0, 34, 68].flatMap((y) => [round(8, y, 84, 30, BLUE), oval(18, y + 11, 8, 8), line([[62, y + 15], [80, y + 15]])]) },
  { id: 'database', name: t('Database'), also: t('sql store table'), parts: [
    line([[10, 14], [10, 84], [28, 94], [50, 97], [72, 94], [90, 84], [90, 14], [10, 14]], GREEN), oval(10, 2, 80, 24, GREEN),
  ] },
  { id: 'cache', name: t('Cache'), also: t('fast memory redis'), parts: [round(6, 10, 88, 80, GREEN), line([[58, 22], [32, 54], [48, 54], [42, 80], [70, 44], [53, 44], [58, 22]], YELLOW)] },
  { id: 'queue', name: t('Queue'), also: t('stream topic events'), parts: [box(0, 28, 100, 44, GREEN), ...[25, 50, 75].map((x) => line([[x, 28], [x, 72]]))] },
  { id: 'storage', name: t('Storage'), also: t('bucket files blob s3'), parts: [line([[10, 14], [22, 94], [78, 94], [90, 14], [10, 14]], GREEN), oval(10, 2, 80, 24, GREEN)] },
  { id: 'cloud', name: t('Cloud'), also: t('provider hosting'), parts: [curve([[20, 82], [4, 64], [18, 44], [30, 20], [58, 14], [76, 34], [98, 50], [90, 78], [60, 84], [20, 82]], BLUE)] },
  { id: 'internet', name: t('Internet'), also: t('web globe world network'), parts: [oval(4, 4, 92, 92, BLUE), oval(30, 4, 40, 92), line([[4, 50], [96, 50]])] },
  { id: 'browser', name: t('Browser'), also: t('website client'), parts: [round(0, 8, 100, 84), line([[0, 30], [100, 30]]), ...[8, 20, 32].map((x) => oval(x, 15, 7, 7))] },
  { id: 'laptop', name: t('Computer'), also: t('laptop desktop client'), parts: [round(14, 12, 72, 54), line([[2, 86], [14, 70], [86, 70], [98, 86], [2, 86]], GREY)] },
  { id: 'phone', name: t('Phone'), also: t('mobile app'), parts: [round(26, 0, 48, 98), line([[42, 87], [58, 87]])] },
  { id: 'container', name: t('Container'), also: t('docker box package'), parts: [
    line([[50, 4], [96, 27], [96, 73], [50, 96], [4, 73], [4, 27], [50, 4]], YELLOW), line([[4, 27], [50, 50], [96, 27]]), line([[50, 50], [50, 96]]),
  ] },
  { id: 'balancer', name: t('Balancer'), also: t('load router proxy gateway'), parts: [oval(0, 32, 36, 36, BLUE), ...[10, 50, 90].map((y) => arrow([[42, 50], [98, y]]))] },
  { id: 'firewall', name: t('Firewall'), also: t('wall security bricks'), parts: [
    [0, 10, 48], [52, 10, 48], [0, 38, 22], [26, 38, 48], [78, 38, 22], [0, 66, 48], [52, 66, 48],
  ].map(([x, y, w]) => box(x, y, w, 24, RED)) },
];

const THINGS: Symbol[] = [
  { id: 'person', name: t('Person', { as: 'shape' }), also: t('user customer actor'), parts: [curve([[14, 96], [22, 60], [50, 44], [78, 60], [86, 96], [14, 96]], BLUE), oval(33, 2, 34, 34, BLUE)] },
  { id: 'team', name: t('Team'), also: t('people users group'), parts: [...person(-6, 10, GREY), ...person(36, 10, GREY), ...person(15, 30, BLUE)] },
  { id: 'agent', name: t('Agent'), also: t('robot bot ai model'), parts: [
    round(12, 28, 76, 60, GREEN), oval(30, 46, 12, 12), oval(58, 46, 12, 12), line([[38, 73], [62, 73]]), line([[50, 28], [50, 14]]), oval(44, 2, 12, 12, GREEN),
  ] },
  { id: 'document', name: t('Document'), also: t('file page spec text'), parts: [
    line([[14, 0], [62, 0], [86, 24], [86, 98], [14, 98], [14, 0]]), line([[62, 0], [62, 24], [86, 24]]), ...[44, 60, 76].map((y) => line([[28, y], [72, y]])),
  ] },
  { id: 'folder', name: t('Folder'), also: t('directory repository'), parts: [line([[4, 16], [38, 16], [48, 30], [96, 30], [96, 88], [4, 88], [4, 16]], YELLOW)] },
  { id: 'branch', name: t('Branch'), also: t('git merge commit'), parts: [
    line([[24, 22], [24, 78]]), curve([[76, 26], [72, 52], [24, 62]]), ...[[14, 2], [14, 78], [66, 6]].map(([x, y]) => oval(x, y, 20, 20, GREEN)),
  ] },
  { id: 'message', name: t('Message'), also: t('chat comment talk'), parts: [line([[4, 8], [96, 8], [96, 70], [46, 70], [24, 94], [24, 70], [4, 70], [4, 8]], BLUE)] },
  { id: 'mail', name: t('Mail'), also: t('email letter'), parts: [box(2, 16, 96, 68), line([[2, 16], [50, 56], [98, 16]])] },
  { id: 'calendar', name: t('Calendar'), also: t('date schedule day'), parts: [
    round(6, 12, 88, 82), line([[6, 36], [94, 36]]), line([[28, 4], [28, 20]]), line([[72, 4], [72, 20]]), ...[20, 44, 68].flatMap((x) => [box(x, 48, 12, 10, GREY), box(x, 70, 12, 10, GREY)]),
  ] },
  { id: 'clock', name: t('Clock'), also: t('time timer wait'), parts: [oval(4, 4, 92, 92), line([[50, 22], [50, 50], [70, 62]])] },
  { id: 'gear', name: t('Settings'), also: t('gear process job'), parts: [
    line(closed(around(32, (i) => (i % 4 < 2 ? 46 : 34))), GREY), oval(36, 36, 28, 28, '#ffffff'),
  ] },
  { id: 'key', name: t('Key'), also: t('secret token access'), parts: [oval(4, 30, 40, 40, YELLOW), line([[44, 50], [96, 50], [96, 68]]), line([[78, 50], [78, 64]])] },
  { id: 'lock', name: t('Lock'), also: t('security private'), parts: [curve([[28, 42], [28, 18], [50, 4], [72, 18], [72, 42]]), round(14, 42, 72, 54, YELLOW), oval(44, 62, 12, 12)] },
  { id: 'chart', name: t('Chart'), also: t('metrics report numbers'), parts: [line([[6, 4], [6, 94], [98, 94]]), box(18, 58, 18, 36, BLUE), box(46, 36, 18, 58, BLUE), box(74, 16, 18, 78, BLUE)] },
  { id: 'idea', name: t('Idea'), also: t('light bulb'), parts: [oval(18, 0, 64, 66, YELLOW), round(37, 66, 26, 20), line([[41, 95], [59, 95]])] },
  { id: 'bug', name: t('Bug'), also: t('fault error problem'), parts: [
    ...[[34, 10, 24], [56, 4, 56], [78, 10, 90]].flatMap(([y, x, to]) => [line([[32, y], [x, to]]), line([[68, y], [100 - x, to]])]),
    line([[42, 22], [34, 6]]), line([[58, 22], [66, 6]]), oval(28, 20, 44, 70, RED), line([[50, 20], [50, 90]]),
  ] },
  { id: 'warning', name: t('Warning'), also: t('risk danger attention'), parts: [line([[50, 6], [98, 92], [2, 92], [50, 6]], YELLOW), line([[50, 38], [50, 66]]), oval(47, 74, 6, 6)] },
  { id: 'done', name: t('Done'), also: t('check yes ok success'), parts: [oval(4, 4, 92, 92, GREEN), line([[28, 52], [44, 68], [74, 34]])] },
  { id: 'failed', name: t('Failed'), also: t('cross no error stop'), parts: [oval(4, 4, 92, 92, RED), line([[32, 32], [68, 68]]), line([[68, 32], [32, 68]])] },
  { id: 'star', name: t('Star'), also: t('favorite important'), parts: [line(closed(around(10, (i) => (i % 2 ? 20 : 48))), YELLOW)] },
  { id: 'flag', name: t('Goal'), also: t('flag milestone release'), parts: [line([[14, 98], [14, 4]]), line([[14, 6], [88, 6], [70, 29], [88, 52], [14, 52], [14, 6]], RED)] },
];

const FLOW: Symbol[] = [
  { id: 'start', name: t('Start'), also: t('begin'), worded: true, parts: [oval(0, 0, 140, 64, GREEN, t('Start'))] },
  { id: 'step', name: t('Step'), also: t('process action task'), worded: true, parts: [round(0, 0, 160, 72, BLUE, t('Step'))] },
  { id: 'decision', name: t('Decision'), also: t('if condition question'), worded: true, parts: [{ type: 'diamond', x: 0, y: 0, width: 190, height: 116, backgroundColor: YELLOW, label: { text: t('Decision?'), fontSize: INSIDE } }] },
  { id: 'data', name: t('Data'), also: t('input output'), worded: true, parts: [line([[26, 0], [170, 0], [144, 72], [0, 72], [26, 0]], GREY), centered(85, 36, t('Data'))] },
  { id: 'end', name: t('End'), also: t('stop finish'), worded: true, parts: [oval(0, 0, 140, 64, RED, t('End'))] },
  { id: 'arrow', name: t('Arrow'), also: t('calls sends connection word'), worded: true, parts: [{ type: 'arrow', x: 0, y: 0, points: [[0, 0], [200, 0]], label: { text: t('calls'), fontSize: INSIDE } } as Part] },
  { id: 'note', name: t('Note', { as: 'sticky' }), also: t('sticky comment'), worded: true, parts: [box(0, 0, 150, 130, YELLOW, t('Note', { as: 'sticky' }))] },
  { id: 'area', name: t('Area'), also: t('group boundary system frame'), worded: true, parts: [{ ...round(0, 0, 340, 220), strokeStyle: 'dashed' } as Part, words(16, 12, t('Area'))] },
];

const SCREENS: Symbol[] = [
  { id: 'window', name: t('Window'), also: t('page screen browser'), worded: true, parts: [round(0, 0, 400, 260), line([[0, 34], [400, 34]]), ...[14, 32, 50].map((x) => oval(x, 12, 10, 10)), words(80, 6, t('Page'))] },
  { id: 'phone-screen', name: t('Mobile'), also: t('phone screen app page'), worded: true, parts: [round(0, 0, 190, 360), line([[0, 44], [190, 44]]), centered(95, 24, t('Page')), line([[70, 346], [120, 346]])] },
  { id: 'button', name: t('Button'), also: t('press action'), worded: true, parts: [round(0, 0, 120, 44, BLUE, t('Button'))] },
  { id: 'field', name: t('Text field'), also: t('input form name'), worded: true, parts: [words(2, 0, t('Name'), 16), round(0, 26, 230, 42)] },
  { id: 'select', name: t('Select', { as: 'field' }), also: t('list menu dropdown choose'), worded: true, parts: [round(0, 0, 200, 42), words(12, 9, t('Choose')), line([[172, 17], [180, 26], [188, 17]])] },
  { id: 'checkbox', name: t('Checkbox'), also: t('option tick'), worded: true, parts: [box(0, 0, 24, 24), line([[5, 12], [10, 19], [20, 5]]), words(36, 0, t('Option'))] },
  { id: 'switch', name: t('Switch'), also: t('toggle on off'), worded: true, parts: [round(0, 0, 52, 26, GREEN), oval(28, 3, 20, 20, '#ffffff'), words(64, 1, t('On', { as: 'switch' }))] },
  { id: 'tabs', name: t('Tabs'), also: t('navigation'), worded: true, parts: [box(0, 0, 90, 38, BLUE, t('One', { as: 'tab' })), box(90, 0, 90, 38, 'transparent', t('Two', { as: 'tab' })), box(180, 0, 90, 38, 'transparent', t('Three', { as: 'tab' }))] },
  { id: 'list', name: t('List'), also: t('rows items'), worded: true, parts: [round(0, 0, 240, 156), ...[52, 104].map((y) => line([[0, y], [240, y]])), ...[0, 1, 2].map((i) => words(16, 14 + i * 52, t('Row {0}', i + 1)))] },
  { id: 'table', name: t('Table'), also: t('grid columns'), worded: true, parts: [
    box(0, 0, 330, 160), ...[40, 80, 120].map((y) => line([[0, y], [330, y]])), ...[110, 220].map((x) => line([[x, 0], [x, 160]])), ...['A', 'B', 'C'].map((letter, i) => centered(55 + i * 110, 20, letter)),
  ] },
  { id: 'card', name: t('Card'), also: t('box tile'), worded: true, parts: [round(0, 0, 230, 140), words(16, 14, t('Title')), ...[60, 82, 104].map((y, i) => line([[16, y], [i === 2 ? 130 : 212, y]]))] },
  { id: 'picture', name: t('Picture'), also: t('image photo'), worded: true, parts: [box(0, 0, 190, 130), line([[8, 122], [62, 58], [98, 98], [130, 66], [182, 122]]), oval(136, 18, 26, 26, YELLOW)] },
];

export const SYMBOLS: { group: string; symbols: Symbol[] }[] = [
  { group: t('Systems'), symbols: SYSTEMS }, { group: t('People and things'), symbols: THINGS }, { group: t('Steps'), symbols: FLOW }, { group: t('Screens'), symbols: SCREENS },
];

/** The parts of a symbol with its name below them, when it has no words. */
export function partsOf({ name, parts, worded }: Symbol): Part[] {
  return worded ? parts : [...parts, words(50, 104, name, 16, { textAlign: 'center' })];
}
