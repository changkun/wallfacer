---
title: "Governing: What a Team Requires, and Who Accepted What"
status: drafted
depends_on:
  - specs/intent/shipping.md
  - specs/intent/github.md
  - specs/cloud/local-edge-and-server.md
  - specs/cloud/local-edge-and-server/team-board.md
affects:
  - internal/coordinator/
  - internal/joining/
  - internal/server/
  - internal/edge/
  - internal/handler/
  - internal/runner/
  - internal/workspace/
  - internal/shipping/
  - frontend/src/shipping/
  - frontend/src/shell/
  - docs/
effort: xlarge
created: 2026-12-26
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Governing: What a Team Requires, and Who Accepted What

An organization with ten people and a hundred agents has two questions that Wallfacer cannot
answer today. *What may happen without a person, and is that so everywhere?* And afterwards:
*who accepted this change, and what had been checked?*

An owner can propose how work ships, and members can look at each other's boards. Nothing can
be required, and nothing says later who decided.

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

On GitHub that is known from one question,
[the rules for a branch](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch), which
returns all that are active. [They](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets)
can ask for a pull request with approvals, for checks and for signatures, and can restrict who
makes a tag. Which permission the question needs is not written there, and has to be tried.

## Assumptions

- A team trusts its members and wants to prevent accidents. One that does not needs the
  rules of the host first.
- Most rules are few and change seldom.
- Members work without a network at times. A rule must hold then as well.
- Not every repository on a computer is the organization's. A member's own projects are none of
  its business.
- Some of what a record holds is about people. In some countries a list of who did how
  much needs the consent of a works council.

## Constraints

- The [data boundary](data-boundary-enforcement.md) stays: no code, no prompt, no path, no log on the
  server.
- A rule says why something is not possible, at the button that is not there.
- One person without an organization has everything that makes sense alone: the record, and paths
  that always need a person.

## Rules

An owner writes them on the page of the organization, as sentences like those of shipping:

| Rule | Values | Held by |
|---|---|---|
| **Work lands** | in the ways that are allowed | Wallfacer; the host if it takes only pull requests |
| **Before it lands, it is looked at by** | nobody · an agent · another person | The host for another person, else wallfacer |
| **Without a person, wallfacer may** | nothing · start tasks · also test and bring up to date · also accept | Wallfacer |
| **A person always looks at changes in** | paths, for example `migrations/**`, `.github/**` | Wallfacer; the host with its owners of code |
| **Code may go to** | the companies whose models may read it | Wallfacer |
| **A task costs at most**, **a month at most** | an amount for each member | Wallfacer |
| **Releases are made by** | everybody · owners | The host with a rule for tags, else wallfacer |

Each has the value "not said", and that is the default.

**"Another person" needs pull requests.** Somebody else has to see the change, the
change is code, and code does not go over the server. So the rule can be chosen only together
with *by a pull request*. The review is the one of the host, which also keeps people from
approving their own.

**What a rule is about are repositories, and not workspaces.** The owner names them:
`github.com/acme/*`. A workspace with one of them follows the rules, whether it is
[shown](local-edge-and-server/team-board.md) or not. Otherwise not showing it would be the way around. A
workspace without one of them never hears of a rule.

**When several hold**, the strictest one does: in a workspace with two repositories, and for a
member of two organizations.

### At the computer

- The computer gets the rules when it joins and each time they change, over the connection that
  exists. It keeps the last ones on disk, so they hold without a network and after a restart.
- **One place asks.** `rules.Allows(what, repositories)` is asked where the action is, in the
  server: the landing, the automation, the start of an agent, the release. Not in the console, which
  shows the answer.
- What is not allowed is shown as such, with the sentence of the rule and the name of the
  organization. A choice of the workspace that a rule forbids is kept and not used, so it is
  back when the rule goes.

### Exceptions

An organization that allows none is worked around in a terminal, where nobody sees it. So a person can say **Do it
anyway**, with a reason. The reason goes into the record. An owner can switch this off for each rule.

There is none for the companies that get the code, because that cannot be taken back.
An agent and the automation never make an exception.

## The record

**It is in git.** Each landing has lines at the end of its commit message:

```
Task: 5b1c9a52 Report of the month
Accepted-by: Anna Berg
Tested: passed
Looked-at: src/week.go, src/month.go by anna
Exception: "Another person looks at it", the site was down
```

| Why there | |
|---|---|
| It cannot be lost, and is with what it is about | A database on a server would be a second truth |
| Nobody has to run a server for it | It works for one person as well |
| Every tool that reads git can read it | An auditor needs no account |
| It names no more than git does already | The author is there anyway |

`Accepted-by: automation` stands there when no person did. That is the line that matters most later.

The lines are a choice of the workspace, and off at first, since some teams keep such lines out
of their history. A rule can ask for them.

When a host squashes a pull request, it writes the message, and the lines may be gone. The text of the
pull request has them too, and the host knows who approved and merged.

**The page.** *Record* under Shipping lists what landed: the change, who accepted it, what had checked it, and
which release has it. It is read from git on the computer that shows it, for each repository
that is there. It filters by *without a person*, *without a test*, *with an exception*, and *nobody
says*, which are commits without the lines. It can be saved as a CSV file.

## What an owner sees

The page of the organization has a third tab, **Rules**: the rules, and for each member whether their
computer has the current ones and which version of wallfacer it runs. One that is too old
for a rule says so.

### What each member spends

The tab also says what the agents of each member have spent, for this month and the last twelve, with the sum
of the organization. The one who pays has to be able to see for what, and a limit for a
month is of no use to an owner who cannot see how near somebody is to it.

| | |
|---|---|
| **What counts** | The tasks and chats of a workspace with a repository of the organization, shown or not. Work in any other workspace is neither counted nor mentioned |
| **What is said** | One amount for each member and month, and the tokens. Not which workspace, task or model |
| **Without an amount** | Not every agent reports what it cost. Its tokens are said with "cost not reported", and never as $0 |
| **Whose number it is** | The computer of the member adds it up. The bill of the provider is the one that counts |
| **What the member sees** | The same numbers, on the same page, and that the owners see them |
| **Order** | By name. How many tasks somebody finished is not said, since that would make a ranking of it |

An owner can switch it off for the organization, for a team that may not keep such a list or
does not want one. The computers then send nothing of it, and the server deletes what it has.

## What goes over the connection

| Frame | Direction | Has |
|---|---|---|
| Rules | to the computer | The rules with their number |
| Rules taken | to the server | The number, the version of wallfacer |
| Spent | to the server | A month, an amount, tokens. The member is known from the connection |

Exceptions are not sent. They are in git, where those who may see the code see them.

## Left out

- **A language for policies.** Seven sentences cover what the teams asked about in
  [shipping](../intent/shipping.md#checked-against-how-teams-work) and can be read aloud. A language would need tests of its own.
- **Signed records.** A signature by a key on the computer proves no more than the commit does. A
  team that needs it signs its commits.
- **Approving on the server.** Whoever approves has to see the code.
- **Roles beside owner and member.** The host has the finer ones.

## Steps

Each is of use without the next one.

1. The lines in the commit, and the page *Record*. For one person as well.
2. *A person always looks at changes in*, as a choice of the workspace: the automation leaves such
   work to the person, and the card says why.
3. The rules on the server, and the one place on the computer that holds them.
4. What the host holds: read its rules for the branch, and say it beside each rule.
5. Exceptions, and the tab for owners with what each member spends.

## Tests

- A rule that arrives while an agent works, and one that arrives while the computer is offline and
  is there after a restart.
- Each rule at the place that acts: the automation does not accept, a landing by push is refused, an
  agent of another company does not start.
- A workspace with a repository of the organization that is not shown follows the rules; one without
  does not, and sends nothing.
- Two organizations: the stricter one holds.
- An exception is in the commit; the automation makes none.
- The record from a history with the lines, without them, and after a squash.
- The server gets the three frames and nothing else.
- What a member spends: a workspace without a repository of the organization adds nothing, an agent that reports no
  cost adds its tokens and no $0, another member does not see it, and after the switch nothing is
  sent and nothing is left.

## Open questions

1. **Do the rules hold in a workspace that a member does not show to the team?** Showing a workspace is
   the choice of its member. Anna works on `acme/api` and has not switched that on. The organization
   says that a person looks at each change. Here the rule holds for her as well, and she
   sees that it does. The other way, whoever does not want a rule only has to stop showing the workspace.
2. **Is there a way to the record for somebody without the repository?** The record is in the commits, so
   everybody with the repository can read it. An auditor or a manager without access to the code
   cannot. Here a member saves the list as a CSV file and gives it to them. The other way is a page on the server,
   which would then hold the titles of the changes and who accepted them.

Decided on 2026-12-27: owners see what each member spends.
