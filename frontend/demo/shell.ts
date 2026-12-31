// The shell of the terminal. It knows a few commands of the example project, and has the lines of
// each ready. It speaks as the server does, see src/terminal/connection.ts.
import { FOLDER, newID } from './world';

const PROMPT = 'agentlog % ';
const LINE_MS = 260;

const TESTS = ['?   \tagentlog\t[no test files]', 'ok  \tagentlog/internal/api\t0.214s', 'ok  \tagentlog/internal/cli\t0.091s', 'ok  \tagentlog/internal/entries\t0.048s', 'ok  \tagentlog/internal/oauth\t0.127s', 'ok  \tagentlog/internal/report\t0.031s'];
const COMMANDS: Record<string, string[]> = {
  'go test ./...': TESTS,
  'make test': ['go vet ./...', 'go test ./...', ...TESTS],
  'git status': ['On branch main', 'nothing to commit, working tree clean'],
  ls: ['Makefile   README.md  docs       go.mod     internal   main.go    specs      web'],
};
const HELP = `The demo knows only these commands: ${Object.keys(COMMANDS).join(', ')}`;

const text = (said: string) => new TextEncoder().encode(said).buffer;
const read = (data: string) => new TextDecoder().decode(Uint8Array.from(atob(data), (c) => c.charCodeAt(0)));

export class ShellSocket {
  readyState = 0;
  binaryType: BinaryType = 'arraybuffer';
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: string | ArrayBuffer }) => void) | null = null;
  onclose: ((e: { code: number }) => void) | null = null;

  private shells: string[] = [];
  private active = '';
  private line = '';
  private runs: ReturnType<typeof setTimeout>[] = [];

  constructor() {
    setTimeout(() => {
      this.readyState = 1;
      this.onopen?.();
      this.open();
    });
  }

  send(message: string) {
    const { type, data = '', session = '' } = JSON.parse(message) as { type: string; data?: string; session?: string };
    if (type === 'input') for (const key of read(data)) this.press(key);
    else if (type === 'create_session') this.open();
    else if (type === 'switch_session') this.show(session);
    else if (type === 'close_session') this.end(session);
  }

  close(code = 1000) {
    if (this.readyState === 3) return;
    this.readyState = 3;
    this.stop();
    this.onclose?.({ code });
  }

  private open() {
    const id = newID();
    this.shells.push(id);
    this.show(id);
    this.write(PROMPT);
  }

  private show(id: string) {
    this.active = id;
    this.line = '';
    this.stop();
    this.onmessage?.({ data: JSON.stringify({ type: 'sessions', sessions: this.shells.map((one) => ({ id: one, cwd: FOLDER, active: one === id })) }) });
  }

  private end(id: string) {
    this.shells = this.shells.filter((one) => one !== id);
    if (!this.shells.length) this.close();
    else this.show(id === this.active ? this.shells.at(-1)! : this.active);
  }

  private write(said: string) { this.onmessage?.({ data: text(said) }); }

  private stop() {
    this.runs.forEach(clearTimeout);
    this.runs = [];
  }

  private press(key: string) {
    if (key === '\x03') {
      this.stop();
      this.line = '';
      this.write(`^C\r\n${PROMPT}`);
    } else if (this.runs.length) return;
    else if (key === '\r') this.run();
    else if (key === '\x7f') {
      if (this.line) this.write('\b \b');
      this.line = this.line.slice(0, -1);
    } else if (key >= ' ') {
      this.line += key;
      this.write(key);
    }
  }

  private run() {
    const command = this.line.trim();
    this.line = '';
    this.write('\r\n');
    const lines = command ? COMMANDS[command] ?? [HELP] : [];
    lines.forEach((line, i) => this.runs.push(setTimeout(() => this.write(`${line}\r\n`), LINE_MS * (i + 1))));
    const over = () => { this.runs = []; this.write(PROMPT); };
    if (lines.length) this.runs.push(setTimeout(over, LINE_MS * (lines.length + 1)));
    else over();
  }
}
