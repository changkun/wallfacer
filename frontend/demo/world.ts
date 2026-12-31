// The state of the demo. All that can change is here once: the board, the Inbox, the numbers of
// the sidebar and the streams read it, so that they always agree.
import type { AgentAction, AgentAtWork, ChatMessage, ChatSession, CommentList, FolderGit, Notice, Preview, ProjectHere, ShippingPage, Task, TaskCounts, TaskEvent, WorkspaceState } from '../src/api/types.gen';
import { answerTo, recorded } from './answers';
import { Channels } from './channels';
import { answer } from './comments';
import { PARALLEL } from './computer';
import { previewOf, RUNNING } from './exampleApp';
import { Output } from './output';
import { Refusal } from './refusal';
import { onItsWay, withPulls } from './shippingState';

export const FOLDER = '/home/me/agentlog';

/** What a task has beside itself, each at an address of its own. */
const DETAILS = {
  diff: { diff: '', behind_counts: {} }, comments: { threads: [] }, commits: [], evidence: { requirements: [] }, oversight: { status: 'pending', generated_at: '' },
  pr: { repositories: [], offered: false }, spans: { spans: [] }, 'turn-usage': [],
} as const;
export type Detail = keyof typeof DETAILS;

export const now = () => new Date().toISOString();
export const newID = () => crypto.randomUUID();

interface Parts {
  workspace: WorkspaceState;
  tasks: Task[];
  chats: ChatSession[];
  messages: Map<string, ChatMessage[]>;
  shipping: ShippingPage;
  notices: Notice[];
}

export class World {
  readonly channels = new Channels();
  readonly outputs = new Map<string, Output>();
  readonly events = new Map<string, TaskEvent[]>();
  /** What the agents of the tasks do at this moment. */
  private readonly actions = new Map<string, AgentAction>();
  /** The chat whose agent answers now, or ''. */
  answering = '';
  /** The apps that run, one from the working copy of a task. */
  previews: Preview[] = [previewOf(RUNNING, 'running')];
  readonly comments: CommentList = { threads: [] };
  /** The remote has two commits that are not here yet, and lacks one. */
  branch: FolderGit = { path: FOLDER, name: 'agentlog', is_git_repo: true, branch: 'main', main_branch: 'main', has_remote: true, ahead_count: 1, behind_count: 2, behind_main_count: 0 };
  /** What the state says at an address, in place of the recording. */
  private readonly said = new Map<string, unknown>();

  readonly workspace: WorkspaceState;
  readonly project: ProjectHere = { id: '', name: 'General', goal: '' };
  tasks: Task[];
  chats: ChatSession[];
  readonly messages: Map<string, ChatMessage[]>;
  shipping: ShippingPage;
  notices: Notice[];

  constructor(parts: Parts) {
    this.workspace = parts.workspace;
    this.chats = parts.chats;
    this.messages = parts.messages;
    this.shipping = onItsWay(parts.shipping, parts.tasks);
    this.tasks = withPulls(parts.tasks, this.shipping);
    this.notices = parts.notices;
  }

  /** The state of the recording. */
  static async open(): Promise<World> {
    const [workspace, tasks, { threads: chats }, shipping, { notices }] = await Promise.all([
      answerTo('GET ', '/'), answerTo('GET /tasks', '/tasks'), answerTo('GET /agent/sessions', '/agent/sessions?includeArchived=true'),
      answerTo('GET /shipping', '/shipping'), answerTo('GET /api/notices', '/api/notices'),
    ]);
    workspace.parallel_limit = PARALLEL;
    const messages = await Promise.all(chats.map(async ({ id }) => [id, await answerTo('GET /agent/messages', `/agent/messages?thread=${id}`)] as const));
    return new World({ workspace, tasks, chats, messages: new Map(messages), shipping, notices });
  }

  // ---- Comments on files

  /** The task or the chat that got comments on files has done what it does. */
  answerComments(by: string) {
    answer(this.comments.threads.filter((thread) => thread.receiver?.id === by));
    this.channels.tell('/comments/stream', 'comments', {});
  }

  // ---- Tasks

  task(id: string): Task {
    const task = this.tasks.find((t) => t.id === id);
    if (!task) throw new Refusal(404, 'task_not_found', 'This task is not there any more.');
    return task;
  }

  /** Puts a new task on the board. */
  add(task: Task) {
    this.tasks.push(task);
    for (const [what, empty] of Object.entries(DETAILS)) this.said.set(`/tasks/${task.id}/${what}`, empty);
    this.events.set(task.id, []);
    this.outputs.set(task.id, new Output());
    this.tell(task);
  }

  /** Changes the task in place, so what it was has to be read before. */
  change(id: string, change: Partial<Task>): Task {
    const task = Object.assign(this.task(id), change, { updated_at: now() });
    if (task.status !== 'in_progress') this.actions.delete(id);
    this.tell(task);
    return task;
  }

  private tell(task: Task) {
    this.channels.tell('/tasks/stream', 'task-updated', task);
    this.channels.tell('/tasks/stream', 'counts', this.counts());
    this.channels.tell('/tasks/stream', 'agents', this.agents());
  }

  /** What the agent of a task does from now on. Nothing is what is not known. */
  does(id: string, action?: AgentAction) {
    const last = this.actions.get(id);
    if (action && last && action.tool === last.tool && action.on === last.on) return;
    if (action) this.actions.set(id, action);
    else this.actions.delete(id);
    this.channels.tell('/tasks/stream', 'agents', this.agents());
  }

  counts(): TaskCounts[] {
    const count = (...of: Task['status'][]) => this.tasks.filter((t) => t.kind !== 'routine' && of.includes(t.status)).length;
    return [{ workspace: this.workspace.workspace.id, in_progress: count('in_progress', 'committing'), waiting: count('waiting', 'failed') }];
  }

  agents(): AgentAtWork[] {
    const chat = this.answering ? [{ kind: 'chat' as const, id: this.answering, started_at: now() }] : [];
    return [...this.tasks.filter((t) => t.status === 'in_progress').map((t): AgentAtWork => ({ kind: 'task', id: t.id, activity: 'implementation', started_at: t.steps?.at(-1)?.started ?? t.updated_at, action: this.actions.get(t.id) })), ...chat];
  }

  /** The timeline of a task. */
  async eventsOf(id: string): Promise<TaskEvent[]> {
    const known = this.events.get(id);
    if (known) return known;
    const { events } = await answerTo('GET /tasks/{id}/events', `/tasks/${id}/events?after=0&limit=1000`);
    this.events.set(id, events);
    return events;
  }

  async happened(id: string, event_type: TaskEvent['event_type'], data: unknown) {
    const events = await this.eventsOf(id);
    events.push({ id: (events.at(-1)?.id ?? 0) + 1, task_id: id, event_type, data, created_at: now() });
  }

  /** What the agents of a task have written. */
  async outputOf(id: string): Promise<Output> {
    const known = this.outputs.get(id);
    if (known) return known;
    const said = await recorded(`/tasks/${id}/logs?after=0&format=events`);
    const output = this.outputs.get(id) ?? new Output(said?.stream, !!said && !said.ended);
    this.outputs.set(id, output);
    return output;
  }

  // ---- What is said at an address

  saidAt(name: string): unknown { return this.said.get(name); }
  sayAt(name: string, value: unknown) { this.said.set(name, value); }
  say(id: string, what: Detail, value: unknown) { this.sayAt(`/tasks/${id}/${what}`, value); }
  async detail<T>(id: string, what: Detail): Promise<T> {
    const name = `/tasks/${id}/${what}`;
    return structuredClone(this.said.get(name) ?? (await recorded(name))?.json ?? DETAILS[what]) as T;
  }

  // ---- The rest

  /** The workspace has changed, as by a switch. */
  workspaceChanged() { this.channels.tell('/tasks/stream', 'workspace', this.workspace); }
  projectChanged() { this.channels.tell('/tasks/stream', 'projects', [this.project]); }

  chat(id: string): ChatSession {
    const chat = this.chats.find((c) => c.id === id);
    if (!chat) throw new Refusal(404, 'chat_not_found', 'This chat is not there any more.');
    return chat;
  }
  answers(chat: string) {
    this.answering = chat;
    this.channels.tell('/tasks/stream', 'agents', this.agents());
  }

  /** Something the person is told, also while they are on another page. */
  notify(notice: Omit<Notice, 'id' | 'at'>) {
    const told = { ...notice, id: newID(), at: now() };
    this.notices = [told, ...this.notices];
    this.channels.tell('/api/notices/stream', 'notice', told);
  }
}
