# Rules

An organization can say what it requires of the work in its repositories: how work lands, who looks at it before, what agents may do alone, and what they may cost. An owner writes the rules once, and they hold on the computers of all members.

This needs a [server](plan.md#running-a-server) of your team, and computers that are [connected](plan.md#connecting-to-a-server) to it. Two of the rules are also useful to one person without a server: [changes that a person always looks at](automation.md#files-that-a-person-always-looks-at) and [the record](shipping.md#the-record).

## Writing the rules

Open the page of your organization on the server, then **Rules**. Only owners can change them; members read them there.

1. Under **The rules are about**, enter your repositories, one in each line: `github.com/acme/shop`, or `github.com/acme/*` for all of an owner. **Left out** takes those that the rules are not about, such as a playground.
2. Say what you require. What you leave alone is up to each member, as before.
3. Press **Put in force**. The computers of the members follow within moments, or as soon as they are connected again.

| Rule | What you can say |
|---|---|
| **It lands on the main branch** | By a pull request, by a pull request that somebody merges, or by a push |
| **Before it lands, it is looked at by** | An agent, which is the [review](automation.md#how-a-review-works), or another person, who approves the pull request on GitHub |
| **A person always looks at changes in** | Files and folders, such as `migrations/` or `*.sql` |
| **Only owners make releases** | On or off. It is about releases with a tag |
| **Each commit says who accepted it** | On or off. See [The record](shipping.md#the-record) |
| **Without a person, Wallfacer may** | Nothing, start tasks, or do all but accept work |
| **Code may go to the models of** | Claude, OpenAI, Cursor, other providers |
| **A task costs at most** | An amount in US dollars |
| **A member spends in a month at most** | An amount in US dollars, the same for all |

## Where they hold

A rule holds for repositories. A board with one of them follows the rules, whether the team shares it or it is yours alone, because the work lands in the same place. Your other projects are not affected, and the server learns nothing of them.

**Rules of …**, in the settings of a workspace, lists those that hold there, and says how much you have spent this month if there is a limit.

- **How work lands** takes the place of what the workspace has chosen. Your choice is kept, and counts again when the rule is gone. Work that lands only on your computer still does that, since nobody else gets it. A branch other than the main one is not affected.
- **Another person** is somebody who approves the pull request on GitHub. Until then, Wallfacer does not merge it.
- **An agent** has to have looked at the work as it is now. What it found is for you to judge.
- **Without a person** is about the [automation](automation.md) and about [routines](routines.md). A switch that a rule stops says so.
- **Models**: a task that has chosen another one runs on one that is allowed, and says so. If none of those is connected, no agent starts.
- **Limits** count what the agents report, and not every agent reports a cost. A task that has reached one waits, and its card says "Held by a rule". When the month is spent, no agent starts, tests or reviews by itself, and chats give no answer until the next month. Work that is done can still land. A month begins at midnight UTC.

The rules also hold while your computer has no connection, and after a restart. They end when you disconnect it from the server.

## Doing it anyway

Sometimes a rule has to wait, for example because GitHub is down. For five of the rules a person can go past it: how work lands, the review by an agent, both limits, and releases. Wallfacer asks for the reason, and writes it into the commit:

```
Accepted-by: Ada
Exception: not by a pull request (GitHub is down)
```

- When a rule stops something that you asked for, the question comes by itself. To land work another way, open the task and press **Land as chosen…**.
- An exception is for one task, and ends when its work has landed. That of a release is in the text of its tag.
- Agents and the automation cannot make one.
- An owner can choose **Without exception** beside a rule. If another person has to approve the work, there is no exception to the way it lands either.
- Chats have no commit, so they cannot go past the limit of the month.

## What keeps people from going around them

Wallfacer keeps mistakes out. Somebody who pushes from a terminal is not stopped by it. What nobody must be able to do has to be forbidden on GitHub as well.

In the settings of a workspace, each rule about landing, approval and releases says whether GitHub holds it too. If it says that this is not known, GitHub did not answer the question, which happens for example without a [connection to GitHub](configuration.md#github-tab).

On the page of the organization, **Computers** lists which computers have the current rules. A Wallfacer from before there were rules does not follow them. The list says so, and an update helps.

## What members spend

**What members spend**, below the rules, shows owners what the agents of each member have used on work in these repositories: the amount and the tokens, for this month and up to twelve before. It says nothing of which task, board or model it was, because an owner may not have access to the code.

Members see their own numbers on the same page. The computers send them at least every ten minutes while they are connected.

- **Cost not reported** stands where an agent said only how many tokens it used.
- The numbers are what the agents report. The bill of the provider is the one that counts.
- When somebody leaves the organization, their numbers are deleted.

**Owners see what each member spends** can be switched off, for a team that does not want such a list or may not keep one. The computers then send nothing, and what they have sent is deleted. The limit for a month then counts on each computer by itself, and no longer all computers of a person together.

## See also

- [Team](team.md): one board for all of you
- [Shipping](shipping.md): how work lands and is released, and the record
- [Automation](automation.md): what Wallfacer does by itself
- [Configuration](configuration.md#wallfacer-web): running a server
