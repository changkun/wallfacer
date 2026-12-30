# Technical Internals

These pages are for people who change Wallfacer. They explain how it is built, what must always hold, and where to begin reading the code. How to use it is in the [User Manual](../guide/usage.md); the words of the guide, such as workspace, workflow and spec, are explained in [Concepts](../guide/concepts.md).

Read the first two pages in order. After that, read the page of the part you want to change. Each page can be read alone, a fact stands on one page only, and the others link to it.

## Reading Order

1. [Architecture](architecture.md): the parts of the program, the way of a task through them, and what holds everywhere.
2. [Development Setup](development.md): how to build, run and check Wallfacer, and how a release is made.
3. [Task Lifecycle](task-lifecycle.md): the states of a task, what happens in a run, and what follows when it fails or the server stops.
4. [Data and Storage](data-and-storage.md): what is stored about a task, in which files, how long, and how the files of an earlier version are converted.
5. [Working Copies and Git](git-worktrees.md): how a task gets its own copy of the project, and how its work is committed and merged.
6. [Hooks](hooks.md): the commands and instructions that a person has set for the moments of a task, how one runs, and what follows when it does not pass.
7. [Preview](preview.md): how the app of a task is started, how its page is found, and what the page may do.
8. [Shipping and GitHub](shipping.md): how work goes through pull requests and into releases, what the server asks GitHub, and how a task begins with an issue.
9. [Agents, Workflows and Harnesses](agents.md): how an agent program is started and read, and how the agents of a workflow follow each other.
10. [Automation](automation.md): what the server does with tasks by itself, and what makes it stop.
11. [Schedule](schedule.md): the events of the person, the calendars they are read from, what is planned for them, and how a reminder reaches them.
12. [Notes](notes.md): what was said, how an agent without tools writes it up, and what becomes of it.
13. [Plan Mode](plan-mode.md): specs, how they become tasks and are compared with the result, and how the chat works.
14. [Comments](comments.md): how a comment stays with its lines, which agent gets it, and how the answer comes back.
15. [Workspaces and Configuration](workspaces-and-config.md): what a workspace is, and where settings, harness and prompts come from.
16. [Languages](languages.md): how a text of the console is written, how it gets its Chinese, and how a language is added.
17. [API and Transport](api-and-transport.md): what a request and an answer look like, how a client follows changes, and how a route is added.
18. [Sign-in and Identity](auth-and-identity.md): the two servers of the program, who may use each, and what an account adds.
19. [Boards of a Team](team-boards.md): who may see a board that a team shares, how a computer keeps in step with it, and how work changes hands.
20. [Rules and the Record](rules.md): what an organization requires, where that is held, and who accepted what.
21. [Sandbox Proxy Identity](service-identity.md): the proxy to the model providers for agents that run elsewhere.

## Keeping These Pages True

A change to the program changes its page in the same commit. The code is always right, so write down what it does, and why, but leave out what the code shows better by itself: lists of files, line numbers and function bodies. The routes are in `api-contract.json`, which `make api-contract` writes.

Some of these pages are read by the program or by tests. The console takes the order of the pages from the list above, one page in each line. The table of states and the state diagram in [Plan Mode](plan-mode.md#spec-states) are compared with the code by a test.
