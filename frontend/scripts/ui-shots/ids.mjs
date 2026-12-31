// What the demo data and the scenes both name.

/** The address of whoever is signed in. Its parts stand apart, so that no program that collects addresses finds it in a file. */
export const MAIL = ['changkun', 'latere.ai'].join('@');

const id = (digit) => `${digit.repeat(8)}-${digit.repeat(4)}-4${digit.repeat(3)}-8${digit.repeat(3)}-${digit.repeat(12)}`;

/** Where the repository of the example is said to be. Its pages exist, so that a link to it leads somewhere. */
export const REPOSITORY = 'https://github.com/changkun/wallfacer';

export const TASK = {
  signIn: id('1'), // done, with everything that a task can have
  restore: id('2'),
  signOut: id('3'), // running
  csv: id('4'), // waiting, with a review that has found problems
  tags: id('5'), // failed
  signInPage: id('6'), // backlog, waits for another one
  month: id('7'), // backlog, scheduled
  importing: id('8'), // backlog
  running: id('9'), // waiting, done by a workflow of one's own, with a debate about it
  links: id('a'), // done, made by a routine
};
export const ROUTINE = { links: id('b'), updates: id('c'), tidy: id('d') };
export const CHAT = {
  polling: 'c1111111-1111-4111-8111-111111111111',
  failed: 'c2222222-2222-4222-8222-222222222222',
  asked: 'c3333333-3333-4333-8333-333333333333',
  next: 'c4444444-4444-4444-8444-444444444444',
};
