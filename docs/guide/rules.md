# Rules

An organization can say what it requires of the work in its repositories: how work is merged, who looks at it before, what agents may do alone, and whose models may read the code. An owner writes the rules once, and they hold on the computers of all members.

This needs a [server](plan.md#running-a-server) of your team, and computers that are [connected](plan.md#connecting-to-a-server) to it. Two of the rules are also useful to one person without a server: [changes that a person always looks at](automation.md#files-that-need-your-review) and [the record](shipping.md#who-approved-a-change).

## Writing the rules

Open the page of your organization on the server, then **Rules**. Only owners can change them; members read them there.

1. Under **Include**, enter your repositories, one in each line: `github.com/acme/shop`, or `github.com/acme/*` for all of an owner. **Exclude** takes those without rules, such as a playground.
2. Choose what you require. **No rule** leaves it to each workspace.
3. Press **Save**. The computers of the members follow within moments, or as soon as they are connected again.

| Rule | Choices |
|---|---|
| **Merge** | **Pull request**, **By person** in a pull request, or **Push** |
| **Review** | **Agent**, which is the [review](workspaces.md#review), or **Person**, somebody else who approves the pull request on GitHub, before the merge |
| **Files** | A person reviews changes in these files and folders, such as `migrations/` or `*.sql` |
| **Release** | **Owners** alone. It is about releases with a tag |
| **Approval** | On or off: whether commits record who approved the work. See [Who approved a change](shipping.md#who-approved-a-change) |
| **Automation** | **Off**, or **Start** for starting tasks and nothing else |
| **Models** | Latere, Claude, OpenAI, Grok Build, other providers |

## Where they hold

A rule holds for repositories. A board with one of them follows the rules, whether the team shares it or it is yours alone, because the work goes to the same place. Your other projects are not affected, and the server learns nothing of them.

The page **Team** in the [settings of a workspace](workspaces.md#changing-one) lists those that hold there.

- **Merge** takes the place of what the workspace has chosen. Your choice is kept, and counts again when the rule is gone. Work that is merged only on your computer still is, since nobody else gets it. A branch other than the main one is not affected.
- **Another person** is somebody who approves the pull request on GitHub. Until then, Wallfacer does not merge it.
- **Agent** means that agents review the work before it is merged, in the way that the workspace has chosen, or one of them when the review is **Off** there. What it found is for you to judge.
- **Automation** is about the [automation](automation.md) and about [routines](routines.md). A switch that a rule stops says so.
- **Models**: a task that has chosen another one runs on one that is allowed, and says so. If none of those is connected, no agent starts.
- **Money** is not limited by a rule. A task can have a [budget](board.md#writing-a-task), and owners see [what members spend](#what-members-spend).

The rules also hold while your computer has no connection, and after a restart. They end when the computer leaves the organization. If it has joined [several](team.md#several-organizations) that have rules for the same repository, those of the first one hold.

## Bypassing a rule

Sometimes a rule has to wait, for example because GitHub is down. A person can bypass three of the rules: how work is merged, the review by an agent, and releases. Wallfacer asks for the reason and records it in the commit:

```
Accepted-by: Ada
Exception: not by a pull request (GitHub is down)
```

- When a rule stops something that you asked for, Wallfacer asks whether to bypass it. To merge work another way, open the task and press **Bypass…**.
- An exception is for one task, and ends when its work is merged. That of a release is in the text of its tag.
- Agents and the automation cannot make one.
- An owner can choose **No exceptions** beside a rule. If another person has to approve the work, there is no exception to the way it is merged either.

## What keeps people from going around them

Wallfacer keeps mistakes out. Somebody who pushes from a terminal is not stopped by it. What nobody must be able to do has to be forbidden on GitHub as well.

On the page **Team** of a workspace, each rule about merging, approval and releases says whether GitHub holds it too. If the settings on GitHub are unknown, GitHub did not answer the question, which happens for example without a [connection to GitHub](configuration.md#github).

On the page of the organization, **Computers** lists which computers have the current rules. A Wallfacer from before there were rules does not follow them. The list says so, and an update helps.

## What members spend

**Spending**, below the rules, shows owners what the agents of each member have used on work in these repositories: the amount and the tokens, for this month and up to twelve before. A month begins at midnight UTC. It says nothing of which task, board or model it was, because an owner may not have access to the code.

Members see their own numbers on the same page. The computers send them at least every ten minutes while they are connected.

- **Cost not reported** stands where an agent said only how many tokens it used.
- The numbers are what the agents report. The bill of the provider is the one that counts.
- When somebody leaves the organization, their numbers are deleted.

**Track spending**, among the rules, can be switched off, for a team that does not want such a list or may not keep one. The computers then send nothing, and what they have sent is deleted.

## See also

- [Team](team.md): one board for all of you
- [Shipping](shipping.md): how a finished task is merged and released, and who approved it
- [Automation](automation.md): what Wallfacer does by itself
- [Configuration](configuration.md#wallfacer-web): running a server
