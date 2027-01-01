// The story of a task: what a person wrote, what the agent did and said, and what has happened,
// the first thing first. The steps of the agent stand under headings, which are the phases of the
// summary, or the turns where there is none. What has happened between two turns stands between
// the headings, so that the story with every heading folded is the summary of the task.
import type { TaskEvent, TaskRecord, TurnUsageRecord } from '../../api/types';
import type { OversightPhase, TaskOversight } from '../../api/types.gen';
import { t } from '../../i18n';
import { instant } from '../../lib/format';
import { FAILURE, labelOf } from '../../lib/labels';
import { isWorking } from '../../lib/taskStatus';
import type { ActivityRow } from '../../steps/events';
import type { TurnDone } from '../../steps/turns';
import { agentOfTurn, costOfTurns, isOfHook, turnName } from '../turns';
import { answersOf, attemptStart, entriesOf, HAPPENED, plansOf, turnsIn, type Entry, type TurnSpan } from './events';

/** What stands under a heading, in its order: steps, and what has happened while they were done. */
export type Part = { rows: ActivityRow[] } | { entry: Entry };

export interface Section {
  kind: 'section';
  key: string;
  title: string;
  /** Who did it, where several agents share the work and the title does not say it. */
  agent: string;
  /** What the summary says of it. */
  text: string;
  parts: Part[];
  /** When it began, and when the last thing was done in it. */
  at: number;
  until: number;
  /** How long it took, once it is over. */
  ms?: number;
  /** What it has cost, where it is whole turns. */
  cost?: number;
  /** The summary says what is in it, so it need not be open. */
  told: boolean;
}

export type Item = Section | { kind: 'entry'; key: string; entry: Entry } | { kind: 'answer'; key: string; text: string; cut: boolean };

export interface Told {
  task: TaskRecord;
  /** Those of the present attempt. */
  events: TaskEvent[];
  turns: TurnDone[];
  /** The summary of the work, and the one of the tests. */
  work?: TaskOversight;
  tests?: TaskOversight;
  usage: TurnUsageRecord[];
  working: boolean;
}

interface Phase { at: number; turn?: number; title: string; text: string; /** Another one began at the same moment, so nobody knows which steps are whose. */ joined: boolean }
interface Step { row: ActivityRow; at: number }
/** Steps that belong together: those of a phase, or without one those that go on or have the name of their turn. */
interface Group { phase?: Phase; told: boolean; steps: Step[] }
/** A turn with its steps. What an earlier version has kept may lack either the span or the steps. */
interface Block extends Omit<TurnSpan, 'id' | 'at'> { at?: number; rows: ActivityRow[]; answer: string; cut: boolean; within: Entry[] }

function phasesIn(summary: TaskOversight | undefined): Phase[] {
  const phases = summary?.status === 'ready' ? summary.phases ?? [] : [];
  const same = (a: OversightPhase, b: OversightPhase) => a !== b && (a.turn ?? 0) === (b.turn ?? 0) && a.timestamp === b.timestamp;
  return phases.map((p) => ({ at: instant(p.timestamp) || 0, turn: p.turn, title: p.title, text: p.summary, joined: phases.some((q) => same(p, q)) }));
}

/** The steps with their times. A thought belongs to what follows it, and a step without a time to the one before. */
function timed(rows: ActivityRow[], begin: number): Step[] {
  let last = begin;
  const steps = rows.map((row) => ({ row, at: (last = row.from ?? last) }));
  for (let i = steps.length - 2; i >= 0; i--) if (steps[i].row.kind === 'thinking') steps[i].at = steps[i + 1].at;
  return steps;
}

/** Whether a summary was written after something, so that it is about it. 0 is none. */
const knows = (written: number, at: number) => written > 0 && at <= written;

/** Puts the steps of a turn under the phases that begin in it. written is when the summary was made, which knows nothing of later steps. */
function groupsOf(steps: Step[], phases: Phase[], written: number): Group[] {
  const groups: Group[] = [];
  const left = [...phases];
  for (const step of steps) {
    while (left.length && left[0].at <= step.at) groups.push({ phase: left.shift(), told: true, steps: [] });
    const told = knows(written, step.at);
    const group = groups.at(-1);
    if (group && group.told === told && !group.phase?.joined) group.steps.push(step);
    else groups.push({ told, steps: [step] });
  }
  return [...groups, ...left.map((phase) => ({ phase, told: true, steps: [] }))];
}
const endOf = (row: ActivityRow) => row.to ?? row.from ?? 0;

/** The turns and what has happened between them, in the order of the events. */
function inOrder({ task, events, turns }: Told): (Entry | Block)[] {
  const spans = turnsIn(events, task.steps);
  const answers = answersOf(events, task.steps);
  const blocks = new Map(spans.map((span, i): [TurnSpan, Block] => {
    const done = turns.find((t) => t.number === span.number);
    const next = spans[i + 1]?.id ?? Infinity;
    const answer = answers.find((a) => a.id > span.id && a.id < next);
    return [span, { ...span, rows: done?.rows ?? [], answer: done?.answer || answer?.text || '', cut: !!answer?.cut, within: [] }];
  }));
  const placed: { id: number; is: Entry | Block }[] = [...blocks].map(([span, is]) => ({ id: span.id, is }));
  for (const entry of [...entriesOf(events, task), ...plansOf(task, events)].sort((a, b) => a.id - b.id)) {
    const during = spans.findLast((s) => s.id < entry.id && s.endId !== undefined && entry.id < s.endId);
    if (during) blocks.get(during)!.within.push(entry);
    else placed.push({ id: entry.id, is: entry });
  }
  const unplaced = turns.filter((t) => !spans.some((s) => s.number === t.number));
  return [...placed.sort((a, b) => a.id - b.id).map((p) => p.is), ...unplaced.map((t): Block => ({ ...t, test: false, cut: false, within: [] }))];
}

const isBlock = (x: Entry | Block): x is Block => 'rows' in x;

/** Reviewers who work at the same time begin in any order. Between them they stand by their numbers. */
function byNumber(all: (Entry | Block)[]): (Entry | Block)[] {
  const sorted: (Entry | Block)[] = [];
  for (const x of all) {
    let at = sorted.length;
    for (; isBlock(x) && at > 0; at--) {
      const before = sorted[at - 1];
      if (!isBlock(before) || before.number < x.number) break;
    }
    sorted.splice(at, 0, x);
  }
  return sorted;
}

/** Leaves out what the next entry says better, and says how it ended. */
function worthTelling(all: (Entry | Block)[], task: TaskRecord): (Entry | Block)[] {
  return all.flatMap((x, i): (Entry | Block)[] => {
    if (isBlock(x)) return [x];
    const next = all[i + 1];
    const near = [all[i - 1], next].filter((n) => n && !isBlock(n)) as Entry[];
    const last = !all.slice(i + 1).some((n) => isBlock(n) || n.state);
    // Both at the same minute as a rule. Where it comes from is said all the same.
    const start = next && !isBlock(next) && next.first ? all[i + 2] : next;
    if (x.text === HAPPENED.created && start && !isBlock(start) && [HAPPENED.started, HAPPENED.startedAlone].includes(start.text)) return [];
    if (x.text === HAPPENED.answered && near.some((n) => n.person)) return [];
    if (x.state === 'committing' && task.status === 'done' && task.unchanged && !task.merges?.length) return []; // there was nothing to merge
    if (x.text === HAPPENED.waiting && (!last || isWorking(task))) return []; // it waits for its parts then
    if (x.tone === 'err' && isBlock(all[i - 1]) && (all[i - 1] as Block).rows.some((r) => r.error && [x.text, x.body].includes(r.error))) return [];
    if (last && (x.state === 'waiting' || x.state === 'failed') && task.failure_category && task.status === x.state) {
      const why = labelOf(FAILURE, task.failure_category, FAILURE.unknown);
      return [{ ...x, text: x.state === 'failed' ? t('Failed: {0}', why) : why }];
    }
    return [x];
  });
}

export function storyOf(all: Told): Item[] {
  const { task, usage, working } = all;
  const order = worthTelling(byNumber(inOrder(all)), task);
  const blocks = order.filter(isBlock);
  const [work, tests] = [phasesIn(all.work), phasesIn(all.tests)];
  const story: Item[] = [];
  /** The sections in which each turn has its steps. */
  const sectionsOf = new Map<Block, Set<Section>>(blocks.map((b) => [b, new Set()]));
  /** The phase that goes on until something happens between two turns. */
  let phaseOpen: Section | undefined;

  const tell = (entry: Entry) => { story.push({ kind: 'entry', key: `e${entry.id}`, entry }); };
  function begin(title: string, at: number, told: boolean, text = '', agent = ''): Section {
    const section: Section = { kind: 'section', key: `${at}-${title}`, title, agent, text, parts: [], at, until: at, told };
    story.push(section);
    return section;
  }

  /** Adds steps to a section, and what has happened meanwhile between them, or above the heading. */
  function fill(section: Section, steps: Step[], within: Entry[]) {
    for (const { row, at } of steps) {
      for (; within.length && instant(within[0].at) < at; within.shift()) {
        if (section.parts.length) section.parts.push({ entry: within[0] });
        else story.splice(story.indexOf(section), 0, { kind: 'entry', key: `e${within[0].id}`, entry: within[0] });
      }
      const part = section.parts.at(-1);
      if (part && 'rows' in part) part.rows.push(row);
      else section.parts.push({ rows: [row] });
      section.until = Math.max(section.until, endOf(row), at);
    }
  }

  /** What the summary says of a turn, and when it was written. */
  function summaryOf(block: Block, i: number): { phases: Phase[]; written: number } {
    const [phases, of] = block.test && tests.length ? [tests, all.tests] : [work, all.work];
    const [from, to] = [i ? block.at ?? 0 : 0, blocks[i + 1]?.at ?? Infinity];
    return {
      phases: phases.filter((p) => (p.turn ? p.turn === block.number : p.at >= from && p.at < to)),
      written: phases.length ? instant(of?.generated_at) || 0 : 0,
    };
  }

  const ofHook = (block: Block) => !!task.steps?.some((s) => s.turn === block.number && isOfHook(s));

  /** Whether the agent of a turn is at work: it is the last one, or works at the same time as that. */
  const atWork = (block: Block) => working && (block === blocks.at(-1)
    || (!!block.at && !block.end && order.slice(order.indexOf(block)).every(isBlock)));

  function addTurn(block: Block, i: number) {
    const start = block.at ?? block.rows.find((r) => r.from)?.from ?? 0;
    const goesOn = atWork(block);
    // The summary is about the work. What a hook has come to stands with the checks, so its steps need not be open.
    const { phases, written } = ofHook(block) ? { phases: [], written: goesOn ? 0 : Infinity } : summaryOf(block, i);
    if (ofHook(block)) phaseOpen = undefined;
    // An answer after which nobody was asked is a note for the next agent, and that of a test or a hook is its report.
    const following = order[order.indexOf(block) + 1];
    const aside = goesOn || block.test || ofHook(block) || (!!following && isBlock(following) && !ofHook(following));
    const rows: ActivityRow[] = aside && block.answer ? [...block.rows, { kind: 'text', label: 'note', summary: block.answer }] : block.rows;
    const agent = agentOfTurn(task, block.number);
    const name = turnName(block.number, { test: block.test, agent });
    const within = [...block.within];

    const groups = groupsOf(timed(rows, start), phases, written);
    if (!groups.length) groups.push({ told: knows(written, start), steps: [] }); // its steps are gone, or have not begun
    let last!: Section;
    groups.forEach(({ phase, told, steps }, n) => {
      if (phase) last = phaseOpen = begin(phase.title, phase.at || start, true, phase.text, agent);
      else if (n === 0 && phaseOpen && told) last = phaseOpen;
      else { last = begin(name, steps[0]?.at ?? start, told); phaseOpen = undefined; }
      sectionsOf.get(block)!.add(last);
      fill(last, steps, within);
    });
    last.until = Math.max(last.until, block.end ?? 0);
    within.forEach(tell);
    if (!aside && block.answer) story.push({ kind: 'answer', key: `a${block.number}`, text: block.answer, cut: block.cut });
  }

  for (const x of order) {
    if (isBlock(x)) addTurn(x, blocks.indexOf(x));
    else { phaseOpen = undefined; tell(x); }
  }

  const costs = costOfTurns(usage, attemptStart(task), task.steps);
  const sections = story.filter((s) => s.kind === 'section');
  for (const s of sections) {
    const turns = [...sectionsOf].filter(([, of]) => of.has(s));
    const goesOn = turns.some(([block, of]) => atWork(block) && [...of].at(-1) === s);
    if (!goesOn && s.at > 0 && s.until > s.at) s.ms = s.until - s.at;
    if (turns.every(([, of]) => of.size === 1)) s.cost = turns.reduce((sum, [b]) => sum + (costs.get(b.number) ?? 0), 0) || undefined;
  }
  return story;
}

/** All steps, one after the other, for whoever looks for one. */
export const stepsIn = (story: Item[]): ActivityRow[] => story.flatMap((s) => (s.kind === 'section' ? s.parts.flatMap((p) => ('rows' in p ? p.rows : [])) : []));
