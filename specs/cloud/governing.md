---
title: "Governing: What a Team Requires, and Who Accepted What"
status: complete
depends_on:
  - specs/intent/shipping.md
  - specs/intent/github.md
  - specs/cloud/local-edge-and-server.md
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/rules/
  - internal/look/
  - internal/record/
  - internal/account/
  - internal/harness/
  - internal/joining/
  - internal/backup/
  - internal/server/
  - internal/edge/
  - internal/handler/
  - internal/runner/
  - internal/store/
  - internal/workspace/
  - internal/github/
  - frontend/src/rules/
  - frontend/src/server/
  - frontend/src/shipping/
  - frontend/src/shell/
  - frontend/src/task/
  - docs/
effort: xlarge
created: 2026-12-26
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Governing: What a Team Requires, and Who Accepted What

An organization with ten people and a hundred agents has two questions that Wallfacer could not
answer. *What may happen without a person, and is that so everywhere?* And afterwards:
*who accepted this change, and what had been checked?*

An owner can propose how work ships, and a team works on [one board](local-edge-and-server/shared-board.md).
Nothing could be required, and nothing said later who decided. This spec was built in
December 2026. How the code does it is in [Rules and the Record](../../docs/internals/rules.md),
and how it is used in the [guide](../../docs/guide/rules.md).

## What Wallfacer can hold, and what it cannot

This decides the design, so it comes first.

Agents run on the computer of a member, with the member's rights and git credentials. A member
can change wallfacer, or push from a terminal. So **a rule that is held on that computer
prevents mistakes and not intentions**. What must not be possible has to be held where the member has no
rights: at the host of the repository.

| Where | What it can hold | Against |
|---|---|---|
| The host (branch and tag rules) | Who may merge and tag, reviews, checks | Everybody |
| Wallfacer on the computer | What it does by itself, which model gets the code, what it spends, what it offers | Mistakes, and automation that goes too far |
| The server of the organization | What the rules are, and who is a member | It runs no code and has none, so nothing about the work itself |

Wallfacer therefore says for each rule whether the host holds it as well. It never says "enforced"
for what only it holds.

## Assumptions

- A team trusts its members and wants to prevent accidents. One that does not needs the
  rules of the host first.
- Most rules are few and change seldom.
- Members work without a network at times. A rule must hold then as well.
- Not every repository on a computer is the organization's. A member's own projects are none of
  its business.
- A computer has joined one server and one organization at a time, so it has one set of rules.
- Some of what a record holds is about people. In some countries a list of who did how
  much needs the consent of a works council.

## Constraints

- The [data boundary](data-boundary-enforcement.md) stays: no code, no prompt, no path of a computer, no log on the
  server.
- A rule says why something is not possible, at the button that does not do it.
- One person without an organization has everything that makes sense alone: the record, and paths
  that always need a person.
- Nothing leaves a computer because of a rule. Work of a workspace that lands *on this computer*
  goes on to do that, since nobody else gets it.

## Rules

An owner writes them on the page of the organization, as sentences like those of shipping. Each has
the value "not said", which is the default.

| Rule | Values | Holds for |
|---|---|---|
| **Work lands** | by a pull request · by one that somebody merges · by a push | Work for the main branch of a repository |
| **Before it lands, it is looked at by** | an agent · another person | Each task |
| **Without a person, Wallfacer may** | nothing · start tasks · do all but accept | The automation of a workspace |
| **A person always looks at changes in** | paths, for example `migrations/**` | Each task |
| **Code may go to** | the accounts whose models may read it | Each agent |
| **A task costs at most** | an amount | Each task |
| **A member spends in a month at most** | an amount, the same for all | Tasks and chats |
| **Releases are made by** | owners | A release with a tag |
| **Each commit says who accepted it** | yes | [The record](#the-record) |

**What a rule is about are repositories, and not workspaces.** The owner names them:
`github.com/acme/*`, and those that are left out, such as `github.com/acme/playground`. The board of a
team with one of them follows the rules, and so does a member's own board with one: the work lands
in the same repository. A board without one of them never hears of a rule. In a workspace with
one of the repositories and another one, a rule about landing holds for the one, and a rule about
the task or its agents for the whole workspace: a task works in all of its folders.

**A choice that a rule does not allow is kept and not used**, so it is back when the rule goes.
In its place counts what the rule allows:

| Rule | Chosen | What happens |
|---|---|---|
| By a pull request | Push | A pull request that somebody merges |
| By one that somebody merges | One that merges itself | The first |
| By a push | A pull request | A push |
| Any | On this computer | That. Nobody else gets the work. The button that pushes the branch follows the rule |

A branch other than the main one of the remote is not the team's, so work lands there as chosen.

**"Another person" needs pull requests.** Somebody else has to see the change, the
change is code, and code does not go over the server. So this value allows pull requests only, and
cannot be chosen together with *by a push*. The review is the one of the host, which also keeps people from
approving their own. Until somebody has approved, Wallfacer neither merges nor asks the host to merge.

**"An agent"** is the [review](../../docs/guide/oversight.md) that exists. A
person cannot accept work that none has looked at as it is now. What the review has found is for the person to judge.

**"Without a person"** is about what the automation begins. *Start tasks* has the tasks of the
backlog, those with a date, routines, repairs and another try. *All but accept* has tests, reviews
and keeping work up to date as well. What a person has accepted lands also when its agent has to resolve a conflict
on the way, except as said in the next paragraph.

**A person looks at changes in** the paths before the work lands. The automation never accepts such
work. When a person accepts it, they are shown the files and say that they have looked at
them. Work that comes back from the line because of a conflict waits for the person again. A workspace can have
such paths of its own, without an organization. Those of both count.

**"Code may go to"** names accounts, as in the settings: Claude, OpenAI, Cursor, others. For an agent
whose model is not among them the first allowed account that is connected takes over, and the task says so. When none is
connected, no agent starts.

**A limit counts what is known.** Not every agent says what it cost. The rule says that it holds only for
those that do. The month is that of UTC, so that all computers of a member count the same one.

**When the month is spent**, nothing starts an agent without a person: the automation starts, tests and
reviews nothing, and routines wait. A person goes on with a task when they say why. Work that is there lands, since
that costs next to nothing, and the short answers for it, such as a commit message, are given. If the person wants work tested or
reviewed before it lands, it waits for that: what is held back is not the same as what was never wanted.

### At the computer

- The computer asks for the rules when it connects and when the server says that they have changed.
  It keeps the last ones in `rules.json` beside `server.json`, so they hold without a network and after a
  restart. When the computer leaves the server, they are gone.
- **One place answers.** `rules.Book` says which rules hold for some folders. It is asked
  where the action is, in the server: the landing, the automation, the start of an agent, the release. The console
  shows the answer and decides nothing.
- What is not allowed is shown as such, with the sentence of the rule and the name of the
  organization.

### Exceptions

An organization that allows none is worked around in a terminal, where nobody sees it. So a person can say **Do it
anyway**, with a reason. The reason goes into the commit. An owner can switch this off for each rule.

| Rule | An exception is |
|---|---|
| Work lands | This task lands as the workspace has chosen. None when another person has to look: without a pull request they would see nothing |
| Looked at by an agent | This task lands without |
| Paths | None is needed: whoever accepts the work says that they have looked |
| Costs | This task goes on |
| Releases | This release. The reason is in the tag. A release that a command makes has no place for it, so there is none |
| Companies | None. That cannot be taken back |
| Without a person | None. The person can do it by hand |

An exception belongs to a task and ends when its work has landed. An agent and the automation never make one.
For *another person* there is no exception in Wallfacer: the host has the button to merge. The same goes for merging a pull
request in Wallfacer that no agent has looked at. Chats have no commit that could say a reason, so for them the limit
of a month has none.

## The record

**It is in git.** Each landing has lines at the end of its commit message:

```
Task: 5b1c9a52 Report of the month
Accepted-by: Anna Berg
Tested: by an agent, `make check`
Reviewed: by agents, 2 findings
Looked-at: src/week.go, src/month.go
Exception: not by a pull request (the site was down)
```

| Why there | |
|---|---|
| It cannot be lost, and is with what it is about | A database on a server would be a second truth |
| Nobody has to run a server for it | It works for one person as well |
| Every tool that reads git can read it | It outlives wallfacer |
| It names no more than git does already | The author is there anyway |

- `Accepted-by: automation` stands there when no person did. That is the line that matters most later. The name
  is the one that git has for the person.
- `Tested` and `Reviewed` are left out when nobody did it for the work as it is.
- When a task has several commits, each has the line `Task`, and the last one has all of them.
- **An agent cannot write the record.** Lines of this kind in a message that an agent wrote are removed
  before the work lands, whether the workspace has the record or not.

The lines are a choice of the workspace, and off at first: they carry the title of the task, and
everybody who can read the repository sees them. A rule can ask for them. An exception is written with all lines in any case.

When a host squashes a pull request, it writes the message, and the lines may be gone. The text of the
pull request has them too, and the host knows who approved and merged.

**The page.** *Record* on the Shipping page lists what is on the branch, newest first: the change, who accepted it, what had checked it, and
which release has it first. It is read from git on the computer that shows it, for each repository
that is there. It filters by *without a person*, *without a test*, *with an exception*, and *nobody
says*, which are commits without the lines. A merge has the lines of the commits that it brought.

Who has the repository can read it, and nobody else. Whoever has no access to the code
[sees nothing about it](local-edge-and-server/shared-board.md#access-follows-the-repository), and
who accepted which change is about the code. So there is no page of it on the server and no file to
pass on.

## What an owner sees

The page of the organization has another tab, **Rules**: the rules, and for each computer whether it
has the current ones and which version of Wallfacer it runs. One that is too old to
know rules says so. Members see the rules as well, and their own computers.

### What each member spends

The tab also says what the agents of each member have spent, for this month and the last twelve, with the sum
of the organization. The one who pays has to be able to see for what, and a limit for a
month is of no use to an owner who cannot see how near somebody is to it.

| | |
|---|---|
| **What counts** | The tasks that a member owns with their tests and reviews, their chats, and what agents write up in notes, on boards with a repository of the organization. Work on any other board is neither counted nor mentioned |
| **What is said** | One amount for each member and month, and the tokens. Not which board, task or model: an owner may be without access to the code |
| **Without an amount** | Not every agent reports what it cost. Its tokens are said with "cost not reported", and never as $0 |
| **Whose number it is** | The computer of the member adds it up. The bill of the provider is the one that counts |
| **What the member sees** | The same numbers, on the same page, and that the owners see them |
| **Who is there** | The members of today. When somebody leaves, their amounts are deleted |
| **Order** | By name. How many tasks somebody finished is not said, since that would make a ranking of it |

An owner can switch it off for the organization, for a team that may not keep such a list or
does not want one. The computers then send nothing of it, and the server deletes what it has. A limit
for a month then counts on each computer alone. What was spent in this time counts for that limit, and is not
told later either, when an owner switches it on again.

**The computer keeps a ledger**, `spent.json`: for each month what was spent under the rules. The
tasks themselves cannot be the source, because what was spent stays spent when somebody deletes one. The ledger has a name of
its own, so that a computer that joins anew is not counted twice. The server keeps thirteen months. The ledger is in no
backup: an older one would take back what was spent since.

A computer tells what it has every ten minutes, when the rules change and when a month begins. Two computers of one
person can therefore go past a limit together for as long as that.

## What goes over the connection

As for the boards, a frame says only that there is something to ask for, and the rest are requests
with the token of the computer.

| | Direction | Has |
|---|---|---|
| Frame `rules` | to the computer | Nothing. It asks |
| `PUT /api/edge/rules` | to the server | The number of the rules that it holds, the version of Wallfacer, the name of its ledger, and for each month an amount and tokens |
| The answer | to the computer | The rules with their number, the organization, whether the person is an owner, whether spending is said, and what other computers of the person have spent this month |

Exceptions are not sent. They are in git, where those who may see the code see them.

For people there are `GET` and `PUT /api/o/{org}/rules`, and `GET /api/o/{org}/spending`.

## What the host holds

The console says beside each rule whether GitHub holds it too:

| Rule | Held by GitHub when |
|---|---|
| By a pull request | The main branch has the rule *pull request*, or a classic protection asks for reviews |
| Another person | That rule asks for one approval or more |
| Releases | A ruleset for tags restricts who creates one |
| The others | Never. Only Wallfacer holds them |

It comes from [the rules of a branch](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch)
and [the rulesets](https://docs.github.com/en/rest/repos/rules#get-all-repository-rulesets). The page
does not say which permission the questions need. When GitHub does not answer them, the console says that it
is not known.

## Left out

- **A language for policies.** Nine sentences cover what the teams asked about in
  [shipping](../intent/shipping.md#checked-against-how-teams-work) and can be read aloud. A language would need tests of its own.
- **Several sets of rules** for different repositories. The list of those that are left out covers the
  case that was asked about, a playground.
- **Signed records.** A signature by a key on the computer proves no more than the commit does. A
  team that needs it signs its commits.
- **Approving on the server.** Whoever approves has to see the code.
- **The record for people without the repository**, such as an auditor. They get access to the
  repository, or do not see it.
- **Roles beside owner and member.** The host has the finer ones.

## Steps

Each is of use without the next one.

1. The lines in the commit, and the page *Record*. For one person as well.
2. *A person always looks at changes in*, as a choice of the workspace: the automation leaves such
   work to the person, and the card says why.
3. The rules on the server, and the one place on the computer that holds them.
4. What the host holds, said beside each rule.
5. Exceptions, and what each member spends.

## Tests

- A rule that arrives while an agent works, and one that arrives while the computer is offline and
  is there after a restart.
- Each rule at the place that acts: the automation does not accept, a push becomes a pull request, an
  agent of another company does not start.
- A member's own board with a repository of the organization follows the rules; one without
  does not, and sends nothing.
- An exception is in the commit; the automation makes none.
- The record from a history with the lines, without them, after a squash and after a merge. What an agent has written
  itself is not in it.
- The server gets the one request and nothing else.
- What a member spends: a board without a repository of the organization adds nothing, an agent that reports no
  cost adds its tokens and no $0, another member does not see it, two computers of one person are added, and after the switch nothing is
  sent and nothing is left.

## Decided on 2026-12-27

1. Owners see what each member spends.
2. The rules belong to the repository. The question of a board that somebody does not show is gone,
   since a team shares one.
3. The record is for those who can read the repository, and for nobody else.
