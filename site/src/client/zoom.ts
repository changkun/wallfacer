// A picture of the console or a diagram, opened over the whole window to look at it closely:
// wheel, pinch, + and - enlarge it, dragging moves it, a double click fits it
// again, the arrow keys move it, and Escape or a press beside it closes it. The picture gets another size and no transform, so
// that the browser draws it as sharp as it can.

const WORDS = document.documentElement.lang.startsWith('zh')
  ? { title: '放大的图片', more: '放大', less: '缩小', close: '关闭' }
  : { title: 'The picture, enlarged', more: 'Zoom in', less: 'Zoom out', close: 'Close' };

interface Point { x: number; y: number }

const MOVES: Record<string, [number, number]> = { ArrowLeft: [80, 0], ArrowRight: [-80, 0], ArrowUp: [0, 80], ArrowDown: [0, -80] };

export function mountZoom(): void {
  for (const button of document.querySelectorAll<HTMLElement>('[data-zoom]')) button.addEventListener('click', () => open(button));
}

function open(opener: HTMLElement): void {
  const source = [...opener.querySelectorAll<HTMLImageElement | SVGSVGElement>(':scope > img, :scope > svg')].find((picture) => picture.checkVisibility());
  if (!source) return;
  const dialog = document.createElement('dialog');
  dialog.className = 'zoom';
  dialog.setAttribute('aria-label', WORDS.title);
  dialog.innerHTML = `<div class="zoom-stage"></div><div class="zoom-bar"><button type="button" aria-label="${WORDS.less}">−</button><button type="button" aria-label="${WORDS.more}">+</button><button type="button" autofocus>${WORDS.close}</button></div>`;
  const stage = dialog.querySelector<HTMLElement>('.zoom-stage')!;
  const picture = source.cloneNode(true) as HTMLImageElement | SVGSVGElement;
  picture.removeAttribute('loading');
  picture.removeAttribute('style');
  picture.classList.add('zoom-picture');
  picture.addEventListener('dragstart', (e) => e.preventDefault());
  stage.append(picture);
  const [less, more, close] = dialog.querySelectorAll('button');
  const shape = source.getBoundingClientRect();
  const ratio = shape.width / shape.height;

  let width = 0;
  let corner: Point = { x: 0, y: 0 };
  // The middle of the window always shows a part of the picture.
  const held = (at: number, size: number, room: number) => Math.min(room / 2, Math.max(room / 2 - size, at));
  const paint = () => {
    corner = { x: held(corner.x, width, stage.clientWidth), y: held(corner.y, width / ratio, stage.clientHeight) };
    picture.style.width = `${width}px`;
    picture.style.height = `${width / ratio}px`;
    picture.style.left = `${corner.x}px`;
    picture.style.top = `${corner.y}px`;
  };
  const fitted = () => Math.min(stage.clientWidth - 16, (stage.clientHeight - 16) * ratio);
  const fit = () => {
    width = fitted();
    corner = { x: (stage.clientWidth - width) / 2, y: (stage.clientHeight - width / ratio) / 2 };
    paint();
  };
  // Enlarges by a factor and keeps the given point of the stage where it is.
  const enlarge = (factor: number, at: Point = { x: stage.clientWidth / 2, y: stage.clientHeight / 2 }) => {
    const next = Math.min(fitted() * 10, Math.max(fitted() / 2, width * factor));
    corner = { x: at.x - (at.x - corner.x) * (next / width), y: at.y - (at.y - corner.y) * (next / width) };
    width = next;
    paint();
  };

  const place = (e: MouseEvent): Point => {
    const box = stage.getBoundingClientRect();
    return { x: e.clientX - box.left, y: e.clientY - box.top };
  };
  stage.addEventListener('wheel', (e) => {
    e.preventDefault();
    // A pinch on a trackpad comes as a wheel with the control key, in finer steps.
    enlarge(Math.exp(-e.deltaY * (e.ctrlKey ? 0.012 : 0.0018)), place(e));
  }, { passive: false });
  stage.addEventListener('dblclick', fit);

  const fingers = new Map<number, Point>();
  let beside: Point | undefined;
  stage.addEventListener('pointerdown', (e) => {
    beside = e.target === stage ? place(e) : undefined;
    stage.setPointerCapture(e.pointerId);
    fingers.set(e.pointerId, place(e));
  });
  stage.addEventListener('pointermove', (e) => {
    if (!fingers.has(e.pointerId)) return;
    const before = [...fingers.values()];
    fingers.set(e.pointerId, place(e));
    const after = [...fingers.values()];
    const middle = (points: Point[]) => ({ x: points.reduce((sum, p) => sum + p.x, 0) / points.length, y: points.reduce((sum, p) => sum + p.y, 0) / points.length });
    const [was, is] = [middle(before), middle(after)];
    corner = { x: corner.x + is.x - was.x, y: corner.y + is.y - was.y };
    const apart = ([a, b]: Point[]) => Math.hypot(a.x - b.x, a.y - b.y) || 1;
    if (after.length === 2) enlarge(apart(after) / apart(before), is);
    else paint();
  });
  stage.addEventListener('pointerup', (e) => {
    const { x, y } = place(e);
    if (beside && Math.hypot(x - beside.x, y - beside.y) < 4) dialog.close();
  });
  for (const end of ['pointerup', 'pointercancel'] as const) stage.addEventListener(end, (e) => fingers.delete(e.pointerId));

  less.addEventListener('click', () => enlarge(1 / 1.4));
  more.addEventListener('click', () => enlarge(1.4));
  close.addEventListener('click', () => dialog.close());
  dialog.addEventListener('keydown', (e) => {
    if (e.key === '+' || e.key === '=') enlarge(1.4);
    else if (e.key === '-') enlarge(1 / 1.4);
    else if (e.key === '0') fit();
    else if (e.key in MOVES) {
      const [x, y] = MOVES[e.key];
      corner = { x: corner.x + x, y: corner.y + y };
      paint();
    } else return;
    e.preventDefault();
  });
  addEventListener('resize', fit);
  dialog.addEventListener('close', () => {
    removeEventListener('resize', fit);
    dialog.remove();
    opener.focus({ preventScroll: true });
  });
  document.body.append(dialog);
  dialog.showModal();
  fit();
}
