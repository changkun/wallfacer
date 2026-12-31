import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

// The drawings: how the parts of agentlog talk to each other, in the form in
// which Excalidraw saves a drawing, and an empty one. Every field is there, so that opening the
// drawing changes nothing and nothing is saved again.
const INK = '#1e1e1e';
const ORDER = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ';
const shared = (type, i, x, y, width, height, more) => ({
  id: `shape-${String(i).padStart(2, '0')}`, type, x, y, width, height, angle: 0, strokeColor: INK, backgroundColor: 'transparent', fillStyle: 'solid',
  strokeWidth: 2, strokeStyle: 'solid', roughness: 1, opacity: 100, groupIds: [], frameId: null, index: `a${ORDER[i]}`, roundness: null, seed: 1000 + i,
  version: 1, versionNonce: 2000 + i, isDeleted: false, boundElements: null, updated: 1_760_000_000_000, link: null, locked: false, ...more,
});

// Excalidraw's own width of a letter of its hand is about half its size.
const words = (i, x, y, width, text, fontSize = 20, more = {}) => shared('text', i, x, y, width, fontSize * 1.25 * text.split('\n').length, {
  text, fontSize, fontFamily: 5, textAlign: 'left', verticalAlign: 'top', containerId: null, originalText: text, autoResize: true, lineHeight: 1.25, ...more,
});
const arrow = (i, x, y, dx, dy, more) => shared('arrow', i, x, y, Math.abs(dx), Math.abs(dy), {
  points: [[0, 0], [dx, dy]], lastCommittedPoint: null, startBinding: null, endBinding: null, startArrowhead: null, endArrowhead: 'arrow', elbowed: false, roundness: { type: 2 }, ...more,
});
const box = (i, x, y, width, height, backgroundColor, type = 'rectangle') => shared(type, i, x, y, width, height, { backgroundColor, roundness: { type: type === 'ellipse' ? 2 : 3 } });

const [BLUE, GREEN, YELLOW, RED] = ['#a5d8ff', '#b2f2bb', '#ffec99', '#ffc9c9'];
const BOXES = [
  [280, 230, 'agentlog', 'start, stop, week', BLUE], [280, 430, 'Page', 'the hours of a week', BLUE], [600, 430, 'agentlog serve', 'localhost:7171', GREEN],
  [600, 230, 'entries.json', 'and ten copies', YELLOW], [920, 230, 'Latere account', 'signs a person in', RED],
];

function parts() {
  let i = 0;
  const elements = [words(i++, 280, 130, 300, 'How the parts talk', 28)];
  for (const [x, y, name, note, color] of BOXES) {
    elements.push(box(i++, x, y, 200, 100, color), words(i++, x + 18, y + 20, 160, name), words(i++, x + 18, y + 54, 160, note, 16));
  }
  elements.push(
    arrow(i++, 484, 280, 110, 0), arrow(i++, 484, 480, 110, 0), arrow(i++, 700, 426, 0, -90),
    arrow(i++, 380, 226, 640, -4, { points: [[0, 0], [320, -44], [640, -4]], height: 44, strokeStyle: 'dashed' }), words(i++, 660, 148, 150, 'agentlog login', 16),
    words(i++, 920, 410, 250, 'Later: the same entries\non two computers', 20, { strokeColor: '#e03131' }), arrow(i++, 914, 430, -110, -90, { strokeColor: '#e03131', strokeStyle: 'dashed' }),
    words(i++, 280, 570, 420, 'The file stays the only place\nwhere entries are kept.', 20),
  );
  return { type: 'excalidraw', version: 2, source: 'http://localhost', elements, appState: { gridSize: 20, gridStep: 5, gridModeEnabled: false, viewBackgroundColor: '#ffffff', lockedMultiSelections: {} }, files: {} };
}

/** Every drawing has a folder with its name and what was drawn. */
export function writeDrawings(folder) {
  const write = (id, name, created, scene) => {
    mkdirSync(join(folder, id), { recursive: true });
    writeFileSync(join(folder, id, 'about.json'), JSON.stringify({ name, created }));
    if (scene) writeFileSync(join(folder, id, 'drawing.excalidraw'), JSON.stringify(scene, null, 2));
  };
  write('first', 'How the parts talk', '2026-01-05T09:00:00Z', parts());
  write('week', 'The page of a week on a phone', '2026-01-04T09:00:00Z');
}
