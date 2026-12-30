// A film of the console: a picture until it is near, then the recording that fits the page. It plays
// while it is seen, and a person can stop it and open it over the whole screen.

export interface Recording {
  film: string;
  poster: string;
  seconds: number;
  /** When each part begins. */
  parts: number[];
}

/** One <video> with its buttons, in the box that landing.ts draws. `pick` names the recording, `painted` hears of every picture. */
export class Player {
  private readonly recordings: Record<string, Recording>;
  private readonly video: HTMLVideoElement;
  private readonly play: HTMLButtonElement;
  // A person who asked for less motion, or who stopped the film, starts it.
  private wanted = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  private seen = false;
  private version = '';

  constructor(private readonly box: HTMLElement, private readonly pick: () => string, private readonly painted: (player: Player) => void = () => {}) {
    this.recordings = JSON.parse(box.dataset.film!) as Record<string, Recording>;
    this.video = box.querySelector('video')!;
    this.play = box.querySelector<HTMLButtonElement>('.film-play')!;
    const full = box.querySelector<HTMLButtonElement>('.film-full')!;
    const turn = () => { this.wanted = !this.wanted; this.run(); };
    this.play.addEventListener('click', turn);
    this.video.addEventListener('click', turn);
    this.video.addEventListener('playing', () => this.frame());
    full.addEventListener('click', () => {
      this.wanted = true;
      this.run();
      if (document.fullscreenEnabled) void this.video.requestFullscreen();
      else (this.video as HTMLVideoElement & { webkitEnterFullscreen?: () => void }).webkitEnterFullscreen?.(); // an iPhone
    });
    addEventListener('themechange', () => this.change());
    // Nothing is fetched before the film is near, and it rests while out of sight.
    new IntersectionObserver(([entry]) => {
      this.seen = entry.isIntersecting;
      if (this.seen) this.load();
      if (this.version) this.run();
    }, { rootMargin: '100px' }).observe(box);
  }

  get now(): Recording { return this.recordings[this.version]; }
  get at(): number { return this.video.currentTime; }
  get part(): number { return this.now.parts.findLastIndex((start) => this.at >= start - 0.05); }

  /** Goes on from the beginning of a part. */
  from(part: number): void {
    this.video.currentTime = this.now.parts[part];
    this.wanted = true;
    this.run();
  }

  /** The page may want another recording now, which goes on at the same place. */
  change(): void {
    if (!this.version) return;
    this.load();
    this.run();
  }

  private load(): void {
    const next = this.pick();
    if (next === this.version) return;
    const part = this.version ? Math.max(0, this.part) : 0;
    const within = this.version ? this.at - (this.now.parts[part] ?? 0) : 0;
    this.version = next;
    this.video.src = this.now.film;
    this.video.poster = this.now.poster;
    // One still lies below the film and shows at an edge that falls between two pixels of the screen.
    for (const still of this.box.querySelectorAll<HTMLImageElement>('.film-still')) still.src = this.now.poster;
    this.box.classList.add('is-ready');
    this.video.load();
    if (part > 0 || within > 0) this.video.currentTime = (this.now.parts[part] ?? 0) + within;
  }

  private run(): void {
    if (this.wanted && this.seen) void this.video.play().catch(() => { this.wanted = false; this.paint(); });
    else this.video.pause();
    this.paint();
  }

  private paint(): void {
    this.play.classList.toggle('is-playing', this.wanted);
    this.play.setAttribute('aria-label', this.wanted ? this.play.dataset.pause! : this.play.dataset.play!);
    this.painted(this);
  }

  private frame(): void {
    this.paint();
    if (!this.video.paused) requestAnimationFrame(() => this.frame());
  }
}

export const dark = (): string => (document.documentElement.dataset.theme === 'dark' ? '-dark' : '');
