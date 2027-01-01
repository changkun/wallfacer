# 配置

Wallfacer 可以通过设置页面、`~/.latere/.env` 中的环境变量和命令行参数配置，agent 的指令还可以用文件替换。首次运行时会生成 `.env` 文件，里面是带注释的模板。可以直接编辑这个文件，也可以在设置页面更改。服务器每次运行任务前都会重新读取它，所以大多数更改从下一个任务起生效，不需要重启。

## 设置页面

点击侧边栏底部的齿轮图标打开**设置**（侧边栏收起时，在底部的菜单中），或按 `Cmd+,`（或 `Ctrl+,`）。设置的侧边列出全部页面。在手机上先显示列表，打开一个页面后，可以从顶部返回列表。以工作区名称命名的一组页面只与这个工作区有关，见[工作区](workspaces.md#changing-one)。开关、列表和数字更改后立即保存。数字超出范围时不会保存，原因显示在输入框旁边。每次只发送更改过的内容，所以即使同时在 `.env` 中编辑了另一项设置，那项编辑也会保留。

### 运行

- **自动**：与看板的“自动”菜单中的开关相同。见[自动](automation.md)。
- **并行任务数**：每个工作区同时运行多少个任务，没有更改时是 3 个（`WALLFACER_MAX_PARALLEL`）。每个工作区也可以在[自己的设置](workspaces.md#changing-one)中使用不同的数字。[钩子](workspaces.md#hooks)的命令另外计算，同时运行 2 个。
- **防止睡眠**：Wallfacer 运行期间，电脑不会自动睡眠，你离开后 agent 仍能继续工作。屏幕仍然可以关闭。合上笔记本电脑，或者手动让电脑睡眠时，电脑仍会睡眠。这一项默认开启，也可以关闭；对应的变量是 `WALLFACER_KEEP_AWAKE`。在 Linux 上，它需要 GNOME 或 systemd。如果不是 GNOME，手动让电脑睡眠时，系统可能会要求输入密码。

同时运行多少个钩子命令，只能在[设置文件](#files-and-locations)中更改（`WALLFACER_MAX_CHECKS`），因为几乎没有人需要改它。更改之后，这一项会显示在这里，旁边有**重置**。

### 模型

Agent 使用哪些模型，以及提供这些模型的账号。

- **默认**：用于模型为**自动**的任务和对话，以及没有单独设置模型的 agent。如果这里也是**自动**，Wallfacer 会使用页面上第一个已连接账号的默认模型。
- 评审者使用默认模型。有多个评审者时，每个评审者使用不同的账号。[设置文件](#files-and-locations)中的 `WALLFACER_REVIEW_MODEL` 可以另外指定一个模型，用于唯一的评审者，或多个评审者中的第一个。在工作区的设置中，可以[为每个评审者选择模型](workspaces.md#review)。
- 标题、总结和提交说明使用默认模型所属账号的小模型：Claude 是 Haiku，OpenAI 是 GPT-6 Luna。Grok Build、其他服务商，以及自行设置了 API 地址的账号，使用默认模型。`WALLFACER_SMALL_MODEL` 可以另外指定一个模型。

单独设置了模型的 agent 总是使用自己的模型。其他 agent 先看任务或对话的模型，再看这里的模型。

模型列表按运行模型的程序分组，列出每个账号的常用模型。也可以在**旧版本**中输入账号里某个模型的名称，Wallfacer 会原样发送。

#### 账号

每个账号占一行，写明 agent 用什么访问它，例如以谁的身份登录。账号已连接或需要处理时，行尾会显示一个状态：

| 状态 | 含义 |
|---|---|
| **已连接** | 上次测试通过；或者已登录，并且登录后没有测试失败 |
| **不可用** | 上次测试失败。点击这一行可以查看原因 |
| **未保存** | 这一行里有更改还没有保存 |

正在登录或正在测试时，这里也会显示。没有状态的账号还没有连接，或者它的密钥还没有测试过。点击一行可以展开其余内容：上次测试的时间、**测试**、**登录**和输入密钥的字段。

**测试**会向 agent 提一个简短的问题，并显示它是否回答。测试的运行方式与任务相同，但不会在看板上留下卡片。登录或保存密钥之后，测试会自动运行。结果会一直保留，直到 Wallfacer 退出，或者账号的设置或登录发生变化。

有更改时会出现**保存**和**放弃**。这时**测试**使用刚输入的内容，不需要先保存。

| 账号 | 登录 | 其他方式 |
|---|---|---|
| **Latere** | **登录**，用于 [latere.ai 的 agent](#the-agent-at-latereai) | 使用模型的 API 密钥，可以[在平台上创建](https://platform.latere.ai/console/keys)；API 地址 |
| **Claude** | **登录**，或在终端中运行 `claude auth login` | API 密钥，或用 `claude setup-token` 得到的访问令牌；API 地址 |
| **OpenAI** | **登录**，或在终端中运行 `codex login` | API 密钥；API 地址 |
| **Grok Build** | 在终端中运行 `grok login` | xAI 的 API 密钥 |
| **其他服务商** | 在终端中登录，见[下文](#other-providers) | |

对于 Claude 和 OpenAI，点击**登录**会启动 Claude Code 或 Codex，由它在这台电脑的浏览器中打开服务商的页面。登录信息由这个程序保存和更新，因此与你在终端中使用的是同一个登录。如果没有打开页面，请运行那里显示的命令。

如果有多种访问方式，按下面的顺序使用第一个：

1. 已保存的访问令牌
2. 已保存的 API 密钥
3. 程序的登录，或者程序自己的设置中用来输出密钥的命令（Claude Code 的 `apiKeyHelper`）
4. 启动 Wallfacer 的终端中的环境变量，例如 `ANTHROPIC_API_KEY`

Grok Build 不同：登录优先于密钥。要使用密钥，请运行 `grok logout`。

如果 API 地址是另一台服务器，则只能使用密钥。登录 Claude 会取代已保存的访问令牌。已保存的 API 密钥会保留，点击它旁边的**移除**才会删除。

已保存的密钥只显示一部分。密钥字段留空时，密钥保持不变；API 地址留空时，恢复为服务商的地址。

Wallfacer 通过这台电脑上的程序运行账号的模型，例如用 Claude Code 运行 Claude 的模型。如果没有安装这个程序，但保存了 Claude 或 OpenAI 的 API 密钥，并且安装了 Pi，就由 Pi 运行。Latere 的模型不需要程序，Wallfacer 自带运行它们的 agent。这个 agent 可以读取和更改文件、运行命令、打开网页，但不能搜索网络，也没有 MCP 服务器。点击账号的一行，可以看到怎样安装缺少的程序。安装后点击**检查**，不需要重启。如果 Claude 达到了用量上限，而 OpenAI 的账号可以使用，就由后者接手工作，并在任务中注明。

可以使用哪些 Latere 的模型，取决于你为它的密钥选择了哪些。列表中是每个厂商最新的模型，其余的在**旧版本**中。

Agent 以当前用户账号的全部权限运行。请只在信任的电脑上运行 Wallfacer。

#### latere.ai 的 agent

有 latere.ai 的账号时，不需要 API 密钥，就可以让它的 agent 完成任务、在对话中回答。它在 latere.ai 上运行，在共享给它的文件夹中使用这台电脑的文件和命令。费用从账号的余额中扣除。

1. 在 macOS 或 Linux 上安装 [`latere` 命令](https://github.com/latere-ai/latere-cli#install)。
2. 在 **Latere** 一行中点击**登录**，并确认验证码。如果已经[登录](getting-started.md#signing-in)，就没有这个按钮。这个 agent 只能用于个人账号，也只能用于属于个人、不属于组织的工作区。
3. 在同一行中打开 **Agent** 开关。它会列出将要允许的内容，点击**连接**确认。之后，Wallfacer 在运行期间保持这台电脑与 latere.ai 的连接，并共享存放任务工作副本的文件夹。
4. 选择模型。列表中会出现**快速**、**深入**和**持久**，投入的精力依次增加。只有没有连接其他账号时，**自动**才会使用**深入**。

这个开关默认关闭。再次关闭它会断开连接，即使 agent 正在工作。也可以由其他程序连接这台电脑，例如 Latere Studio 或 `latere devices connect`，见[这个命令的文档](https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md)。

使用之前请注意：

- **Agent 读取的内容会发送到 latere.ai，并保存在那里**的会话记录中。它可以读取共享文件夹中的所有内容，包括 `.env` 等含有密码的文件。
- **在任务和对话中，agent 在这些文件夹中更改文件或运行命令之前不会询问**。它可以读取 latere.ai 账号所连接的服务中的内容，但 Wallfacer 不允许它在那里做任何更改。
- **要在对话中使用，还需要共享工作区的文件夹**，写在 `~/.config/latere/device.yaml` 的 `folders` 中。Agent 只能更改其中第一个文件夹中的文件。
- **它无法打开附加的文件**，在对话中也看不到看板上的任务，因为两者都在 Wallfacer 没有共享的文件夹中。请把它需要的内容复制到消息中。
- **命令只能访问允许的主机**，见[网络](https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md#the-network)。在任务中，命令不能使用 git；把仓库的 `.git` 文件夹加入同一文件的 `read_paths` 后，可以用 git 读取，但不能写入。提交由 Wallfacer 完成。
- **标题、总结和提交说明需要另一个账号或 API 密钥**。没有时，任务以它的前几个词为名称，合并时需要自己写提交说明。
- latere.ai 上的会话在 7 天后结束。之后继续的任务或对话会在那里开始新的会话，并把之前的经过告诉 agent。
- 如果 Wallfacer 被强制结束，在它再次启动之前，agent 可能会继续运行，电脑也可能保持连接。可以在 latere.ai 上停止 agent，用 `latere devices pause` 暂停连接。

#### 其他服务商

其他服务商的模型，以及在这台电脑上运行的模型，通过 OpenCode 或 Pi 使用。这两个程序各自保存登录和设置，所以请先在程序中设置服务商，并在终端中试用。

- **Google、xAI、OpenRouter 等服务商**：运行 `opencode auth login`，或在 `pi` 中输入 `/login`，然后选择服务商。OpenRouter 有[在 OpenCode 中设置的说明](https://openrouter.ai/docs/cookbook/coding-agents/opencode-integration)。
- **这台电脑上的模型**：把 Ollama 设置为服务商，步骤见 [Ollama 为 OpenCode 写的说明](https://docs.ollama.com/integrations/opencode)。

然后在任何可以选择模型的地方打开 **OpenCode** 或 **Pi**，按 `provider/model` 的格式输入模型，例如 `ollama/qwen3-coder`。**默认模型**是在那个程序中设置的模型。

#### Claude 中由组织设置的连接器

组织在 claude.ai 上设置的连接器，只有登录 Claude Code 后才能使用。请在**模型**页面用订阅所属的账号登录，移除那里保存的访问令牌或密钥，再在 `claude` 中用 `/mcp` 检查连接。API 密钥和用 `claude setup-token` 得到的访问令牌不能使用连接器。组织对工具设置的限制仍然有效。见 [Claude 的连接器说明](https://code.claude.com/docs/en/mcp#use-mcp-servers-from-claudeai)。

#### 密钥存储位置

**密钥存储位置**在默认模型下方，可以选择设置文件或**系统钥匙串**，默认是设置文件。更改后，已保存的密钥和访问令牌会一起移过去。使用钥匙串时，`.env` 中只留下 `WALLFACER_SECRET_STORE=keyring` 和 `WALLFACER_SECRET_BUNDLE` 中的一个引用，其他设置仍在文件中。各个程序自己保存的登录，以及对服务器的登录，存放在别处。

保存密钥时，以及每次启动 agent 时，钥匙串必须处于解锁状态。在 Linux 上，它需要正在运行的 Secret Service 和会话总线。如果无法读取某个密钥，就不会启动 agent，并会显示原因。Wallfacer 不会改用文件中的密钥。

要把密钥移回 `.env`，请在钥匙串可以打开时选择**设置文件**。如果密钥在钥匙串中，只有 `.env` 文件不足以配置另一台电脑，需要在那里重新输入密钥。

### Agent

为你工作的 [agent 和工作流](agent-graph.md)。打开了工作区时才有这个页面。

### 通用

- **主题**：浅色、深色或跟随系统（与电脑一致）。侧边栏底部的菜单中有同样的选项。它保存在浏览器存储的 `wallfacer-theme` 中。
- **配色**：整个控制台的配色方案，浅色和深色主题都可以使用。`Graphite`（石墨）是默认方案，只有灰色。`Midnight`（午夜）的侧边栏是深蓝色，`Wine`（酒红）的是深红色。保存在 `wallfacer-palette` 中，只对当前浏览器有效。
- **语言**：自动（使用浏览器的语言，控制台没有这种语言时使用英文）、English 或中文。每种语言都以自己的名称显示。选择后会重新加载页面。保存在 `wallfacer-language` 中，只对当前浏览器有效。
- **发送按键**：在对话中或向任务的 agent 发送消息的按键，可以是 Enter 或 `Cmd+Enter`（macOS 以外是 `Ctrl+Enter`）。`Shift+Enter` 换行；单独按 Enter 不发送时，也会换行。保存在 `wallfacer-chat-send-mode` 中。

### 通知

你在看别的内容时，通过哪里接收通知，以及接收哪些通知。**接收方式**中有：

- **浏览器**：点击**允许…**，然后在浏览器的询问中允许。如果显示**已阻止**，说明浏览器拒绝了这个地址的通知，只有你能在浏览器中更改：点击地址旁的图标；在 Safari 中，则打开它的设置，在**网站**中更改。点击通知会打开相关的页面。正在看这个页面时，不会收到它的通知；打开多个标签页时，也只会收到一次。如果浏览器还没有询问过，页面上出现的第一条提醒中也有**允许**按钮。
- **Slack**：用于[离开电脑时](#slack-while-you-are-away)。
- **电脑**：只在装有 `notify-send` 程序的 Linux 上有。没有浏览器显示通知时，由它显示。在 macOS 和 Windows 上，没有浏览器显示的通知会等到下一次打开页面时出现，最多等 1 小时。

如果浏览器已经允许通知，却没有出现，请检查操作系统的通知设置，系统可能阻止了整个浏览器的通知。

**通知内容**中的开关最初全部关闭，对所有工作区有效。[提醒](schedule.md#reminders)在各个日程中设置。

- **等待处理**：任务正在等待处理或已经失败；工作无法合并；合并或发布后的[钩子](workspaces.md#after-merging-and-after-release)失败；有人[写了关于任务的消息](team.md#writing-about-a-task)，或请你领取任务。[自动](automation.md)接下来会自动进行的步骤不会通知，例如再试一次。自动合并的工作和没有响应的远程仓库，会先等 10 分钟再通知。
- **检查**：合并工作的目标分支上，检查开始失败。需要[连接 GitHub](#github)。工作区里有工作在进行时，以及合并后的 2 小时内，会监视分支。
- **错误**：工作区的某个[来源](shipping.md#in-production)出现新的错误，或者某个地址无法访问。有来源的工作区没有打开时，也会监视。
- **每日摘要**：今天有多少日程，[收件箱](inbox.md)中有多少事项等待处理，以及从昨天起合并了什么。可以选择时间和星期几。每天一次；如果当时 Wallfacer 没有运行，最多会晚 4 小时送达；没有内容时不发送。

每件事只通知一次。同时出现的多件事合并为一条通知。开启之前就已经存在的事项不会通知。

#### 离开电脑时使用 Slack

你不在电脑前时，Slack 可以把通知发到手机上。只有 2 分钟内没有人使用 Wallfacer，才会发送。已经在这里看过的不会发送：重新使用页面后，等待发送的通知也不再发送。同时出现的通知合并为一条消息。

1. 点击 **Slack** 和**创建应用**，在打开的页面选择 Slack 工作区，然后点击 **Create**。这个应用归创建者所有，它只能向选定的位置写消息。
2. 在应用中打开 **Incoming Webhooks**。如果 **Activate Incoming Webhooks** 是关闭的，请开启。点击 **Add New Webhook to Workspace**，选择自己的名字，再点击 **Allow**。可能需要 Slack 的管理员批准这个应用。
3. 复制 **Webhook URLs for Your Workspace** 下的网址，在这里输入，然后点击**连接**。第一条消息会立即送达。

之后，Slack 会得到每条通知的标题和正文，例如任务、日程或错误的标题。连接了[手机](other-devices.md#links-in-slack)时，消息中还有打开对应页面的链接。连接之前不会向 Slack 发送任何内容，代码和 agent 的回答永远不会发送。如果发到频道，频道中的所有人都能看到。如果 Slack 中的消息没有出现在手机上，请检查 Slack 的通知设置。

这个网址是保密信息，因为知道它的人都能向那个位置写消息。它与 [API 密钥](#key-storage)存放在同一个地方，也就是钥匙串或文件 `slack.secret`。点击**断开**会从这台电脑上删除它；应用仍留在 Slack 中，直到你在那里删除。如果 Slack 不再接收消息，例如应用已被移除，你会在这里收到通知，页面会显示**已过期**。

### 用量

当前打开的工作区花了多少费用，任务的结果如何，用了多长时间。这个页面在工作区的那一组中。见[过程与用量](oversight.md#the-workspace)。

### GitHub

GitHub 在**连接**页面中占一行。连接 GitHub 账号需要先创建一个个人的 GitHub 应用，Wallfacer 通过它连接。这个应用只需要创建一次。

1. 打开**自建应用**，点击**创建应用**。GitHub 上会打开表单，权限已经填好。在那里勾选 **Enable Device Flow**，保持 **Expire user authorization tokens** 开启，然后创建应用。
2. 输入应用的**客户端 ID**，并把应用网址中 `/apps/` 后面的部分作为名称输入。使用 GitHub Enterprise Server 时，还要输入它的地址。点击**保存**。

然后连接账号：

1. 点击**连接**。页面会显示一个验证码。
2. 点击**打开**，在那里输入验证码并允许这个应用。也可以在另一台设备上完成。
3. 页面会显示账号名称。点击**仓库**，会打开 GitHub 上的页面，在那里选择应用可以访问哪些仓库。

点击**断开**会从这台电脑上删除连接。这个应用在 GitHub 上仍然得到允许，直到你在随后给出的页面上移除它。

Wallfacer 在 GitHub 上的操作都以所连接账号的名义进行，并且只能访问这个账号和应用都有权访问的内容。连接与 [API 密钥](#key-storage)存放在同一个地方，也就是钥匙串或文件 `github.secret`。Agent 得不到它。

换用另一个应用时，需要重新连接。如果应用是在 Wallfacer 能够读取 issue 之前注册的，需要在 GitHub 的应用设置中，在 **Permissions & events** 下为它添加 **Issues: Read-only**。GitHub 会要求安装了应用的人同意。没有这项权限时，其他功能不受影响。

[交付](shipping.md)介绍这个连接的用途。新任务也可以[从 issue](board.md#a-task-from-an-issue) 开始。

### Linear

Linear 在**连接**页面中占一行。连接 Linear 账号后，新任务可以从团队的 [issue](board.md#a-task-from-an-issue) 开始。

1. 点击**创建密钥**，会打开 Linear 中的账号页面，在那里创建个人密钥。如果密钥只有读取权限，可以列出 issue，但工作合并后 issue 不会关闭。
2. 输入密钥，点击**连接**。Wallfacer 会立即试用密钥，并显示它属于谁。

Wallfacer 能看到密钥所属账号能看到的 issue，由它关闭的 issue 会记在这个账号名下。密钥与 [API 密钥](#key-storage)存放在同一个地方，也就是钥匙串或文件 `linear.secret`，之后不再显示。Agent 得不到它。每个人在这里只有一个密钥，所以只能使用一个 Linear 工作区的 issue。

点击**断开**会从这台电脑上删除密钥。它在 Linear 中仍然有效，直到你在那里移除。

最初会列出所有团队的 issue。在[工作区](workspaces.md#changing-one)的 **Linear 团队**页面，可以只选择其中几个团队。

### 日历

日历在**连接**页面中占一行。连接日历后，其中的日程会显示在[日程](schedule.md)页面。各种连接方式见[日历](calendars.md)。

### 组织

这里列出这台电脑加入的组织，以及每个组织的服务器和加入时使用的身份；没有连接时，还会显示原因。团队在组织中共享[看板](team.md)、[规则](rules.md)和[设计文档的评论](comments.md#in-a-team)。

- **加入**：输入服务器的地址。步骤见[连接到服务器](plan.md#connecting-to-a-server)。
- **退出**：断开这台电脑与一个组织的连接。你仍然是成员，工作区也会保留。
- **同步**：发送看板、规则和评论，默认开启。关闭后，不会向任何组织发送内容。

如果启动 Wallfacer 时设置了 [`WALLFACER_COORDINATION_URL`](#operational)，并且没有加入任何组织，这个开关叫做**共享评论**。

### 录音

[录制笔记](notes.md#recording)或[听写消息](chat.md)时，怎样把语音转写成文字。这些设置对所有工作区有效。

**转写**决定由谁来转写：

| 选项 | 含义 |
|---|---|
| **关闭** | 默认值。录音会保留，以后可以再转写。输入框中没有麦克风。 |
| **这台电脑** | 由 [whisper.cpp](https://github.com/ggml-org/whisper.cpp) 的程序 `whisper-cli` 转写。内容不会离开这台电脑。 |
| **服务** | 每段录音都会发送给一个服务，同时发送笔记的标题和参与者的姓名，服务需要这些才能写对名字。这样，其他人的声音也会交给那家公司。 |

选择**这台电脑**时，请安装这个程序，在 macOS 上运行 `brew install whisper.cpp`，再下载一个模型，也就是文件名以 `ggml-` 开头的文件。[模型页面](https://huggingface.co/ggerganov/whisper.cpp)上可以下载。模型越大，错误越少，用时越长。列表中是 `~/.cache/whisper.cpp`、`~/whisper.cpp/models` 和程序所在文件夹中的模型；要使用别处的模型，点击**其他…**。

选择**服务**时，请输入它的地址、模型的名称和密钥。可以使用 OpenAI、Groq，或任何接口相同（`/v1/audio/transcriptions`）的服务，也包括自己运行的服务。地址以 `https://` 开头；以 `http://` 开头的地址只能指向这台电脑。密钥与 [API 密钥](#key-storage)存放在同一个地方，之后不再显示。更改地址后，需要重新输入密钥。

**测试**旁边的**录音**最多录制 10 秒，然后显示转写结果。

- **语言**：自动识别。如果所有人都说同一种语言，可以指定它，这样短句会识别得更准确。选择了转写方式之后，才会有这一项。
- 录音在转写后会删除。没有转写的录音总是保留。要让新的录音保留更久，请先停止 Wallfacer，再把 `~/.latere/recording.json` 中的 `keep` 设为 `week`（7 天）、`month`（30 天）或 `note`（直到你删除）。

### 这台电脑

- **存储**：所有任务的工作副本占用多少磁盘空间。工作副本 7 天未使用后，其中的文件会删除。点击**释放空间**会立即删除所有未在使用的工作副本中的文件。更改会保留，任务继续时文件会恢复。见[任务的工作副本](workspaces.md#the-working-copy-of-a-task)。
- **备份**：把任务、笔记、对话和设置保存到一个文件中。点击**立即备份**时会备份一次；开启**每天**后，每天自动备份一次。两者都使用在这里选择的文件夹。备份包含什么，以及怎样恢复，见[备份](backup.md)。
- **Wallfacer**：版本、源码和许可证。

有新版本时，页面会显示它的版本号、更新内容的链接，以及安装它的命令。侧边栏底部的菜单上会出现一个圆点，菜单中会多出写有版本号的**更新**，点击后打开这个页面。请停止 Wallfacer，运行命令，然后重新启动。在 Windows 上，或者程序的名称不是 `wallfacer` 时，只有链接：请从链接的页面下载新版本，替换旧的程序。

Wallfacer 启动时会向 GitHub 查询最新的版本，之后每天查询一次。它不会发送关于用户、电脑或当前版本的任何信息。在[设置文件](#files-and-locations)中设置 `WALLFACER_LOOK_FOR_UPDATES=false` 后不再查询，也就不会显示新版本。开发版本从不查询。

## 指令

指令告诉各个 agent 要做什么。共有 8 条，每条是一个 Go 模板。**设置 › 指令**按用途列出它们，点击一条会显示内容：

| 设置中的名称 | 文件 | 用途 |
|---|---|---|
| 完善 | `task_prompt_refine.tmpl` | 把几个词扩展成完整的任务描述 |
| 标题 | `title.tmpl` | 为没有标题的新任务命名 |
| 评审 | `review.tmpl` | 给[评审者](workspaces.md#review)的说明，用于评审完成的工作。辩论另有自己的说明 |
| 冲突 | `conflict_resolution.tmpl` | 变基或合并时，任务的工作与其他工作冲突，给任务的 agent 的说明 |
| 提交 | `commit_message.tmpl` | 提交任务的更改时使用 |
| 总结 | `oversight.tmpl` | 撰写 agent 所做工作的总结 |
| 规划（没有设计文档） | `spec_system_empty.tmpl` | 工作区还没有设计文档时，加到规划中 |
| 规划 | `spec_system_nonempty.tmpl` | 工作区有设计文档后，加到规划中 |

更改一条指令后，新的内容会保存为 `~/.latere/prompts/` 中的同名文件。也可以手动编写这个文件。页面会标出哪些指令更改过，并拒绝不是有效模板的内容。这个页面使用接口 `/api/system-prompts`。点击**重置**会删除这个文件。

## 命令行参考

### wallfacer run

启动本地的任务看板服务器，并打开网页界面。

```
wallfacer run [flags]
```

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `-addr` | `ADDR` | `:8080` | 监听地址 |
| `-home` | `WALLFACER_HOME` | `~/.latere` | 存放 Wallfacer 全部数据的文件夹 |
| `-data` | `DATA_DIR` | 上述文件夹中的 `data` | 只存放任务和笔记的文件夹 |
| `-env-file` | `ENV_FILE` | 上述文件夹中的 `.env` | 存放凭据和运行设置的环境变量文件 |
| `-no-browser` | | `false` | 不自动打开浏览器 |
| `-log-format` | `LOG_FORMAT` | `text` | 日志的输出格式：`text` 或 `json` |
| `-log-level` | `LOG_LEVEL` | `info` | 日志的最低级别：`debug`、`info`、`warn` 或 `error`。`debug` 包含对服务器的每个请求 |

启动后会输出地址：`Wallfacer is running at http://localhost:8080`。如果这个端口已被占用，会使用另一个端口。

没有账号也可以启动。有账号可以使用后，agent 才能工作，见[模型](#models)。

按 Ctrl-C 会结束 Wallfacer 和当时正在工作的 agent，关闭终端也一样。正在进行的任务会在下次启动后等待处理。要让 Wallfacer 脱离终端运行，请用 `nohup wallfacer run &` 启动。

`:8080` 表示监听这台电脑的所有地址，所以同一网络中的[其他设备](other-devices.md)也能连接。任务、文件和设置只有凭服务器的密钥，或者从你允许的设备上才能打开。不含数据的控制台页面和 [`/metrics`](oversight.md#from-another-program) 不需要密钥。使用 `-addr 127.0.0.1:8080` 时，只有这台电脑能连接服务器。

#### 再运行一个 Wallfacer

一个文件夹只供一个 Wallfacer 使用。如果它已经在运行，`wallfacer run` 不会再启动一个，而是在浏览器中打开已有的那个，输出它的地址，然后结束。如果已有的那个正在停止，会最多等待 15 秒再启动。

要试用某项功能而不影响现有的工作，可以用单独的文件夹再启动一个：

```
wallfacer run -home /tmp/try
```

它从空白开始，没有第一个的工作区、任务、对话、密钥或连接。这台电脑上对 Claude 或 OpenAI 的登录对两者都有效。如果端口 `8080` 已被占用，它会监听一个空闲端口，并在浏览器中打开。不再需要时，停止它并删除文件夹。在那里输入的密钥可能保存在系统钥匙串中，请先在它的设置中移除。

两者可以同时运行。同一个仓库请只在其中一个里处理，因为它们启动 agent 时互不知情。

`-home` 会移动全部数据，即使设置了 `DATA_DIR` 或 `ENV_FILE` 也是如此。单独使用 `-data` 只移动任务和笔记，工作区、对话和设置仍然共用。不要同时运行两个只有 `-data` 不同的 Wallfacer，否则它们会处理彼此的对话。

### wallfacer status

在终端中输出一个工作区的看板。

```
wallfacer status [flags]
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-addr` | `http://localhost:8080` | 服务器地址 |
| `-home` | `~/.latere` | 要查询的 Wallfacer 的文件夹，与 `wallfacer run` 相同 |
| `-workspace` | 最近打开的工作区 | 工作区的名称或 ID |
| `-watch` | `false` | 每 2 秒刷新一次，直到按 Ctrl-C |
| `-json` | `false` | 以 JSON 输出工作区的任务，供脚本使用 |

这个命令和 `wallfacer spec` 只在终端中使用颜色。设置 `NO_COLOR` 后，在终端中也不使用颜色。

### wallfacer backup

把任务、笔记、对话和设置保存到一个文件中。Wallfacer 可以继续运行。备份包含什么，见[备份](backup.md)。

```
wallfacer backup [flags] [file]
```

没有给出名称，或者给出的是文件夹时，文件名为 `wallfacer-<computer>-<date>-<time>.zip`。只有你可以读取这个文件。已有的文件不会被替换。

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-with-secrets` | `false` | 加入密钥、访问令牌和登录信息，包括钥匙串中的 |
| `-home`、`-data`、`-env-file` | `~/.latere` | 数据的位置，与 `wallfacer run` 相同 |

退出码：`0` 表示已保存，`1` 表示未保存，`2` 表示参数错误。

### wallfacer restore

用备份替换现有的数据。现有的数据会移到别处，不会删除。Wallfacer 运行时，这个命令会拒绝执行。

```
wallfacer restore [flags] <file>
```

参数 `-home`、`-data` 和 `-env-file` 与 `wallfacer backup` 相同。退出码：`0` 表示已恢复，`1` 表示没有更改任何内容，`2` 表示参数错误或没有给出文件。

### wallfacer spec

[规划](plan.md)中处理设计文档的工具。两个命令都处理当前文件夹的设计文档，[无论它们存放在哪里](plan.md#where-specs-are)。在没有安装应用的电脑上，例如运行检查的机器，使用的是 `specs/`。

```
wallfacer spec new [flags] <path>
wallfacer spec validate [flags] [paths...]
```

`spec new` 新建一个设计文档文件，其中的 frontmatter 是有效的。路径必须在某个分类文件夹下，例如 `specs/default/my-feature.md`。参数：`-title`（默认由文件名生成，单词首字母大写）、`-status`（默认 `vague`）、`-effort`（默认 `medium`）、`-author`（默认为 git 的 `user.name`）、`-force`。

`spec validate` 按照设计文档的规则检查全部设计文档。参数：`-specs-dir`（存放设计文档的文件夹，用来代替当前文件夹的设计文档）、`-json`、`-warnings`（默认 `true`）。跨文档的检查（循环依赖、派发的唯一性）总是针对整个依赖图；给出路径只会筛选输出。依赖在所检查的设计文档中查找，受影响的路径在包含这些设计文档的文件夹中查找。在 JSON 报告中，`results` 的每一项都有 `path`、`severity`、`rule` 和 `message`。退出码：`0` 表示没有问题；`1` 表示有验证错误，或者有文件无法解析；`2` 表示参数错误、路径不是设计文档文件，或者设计文档的文件夹不存在或无法读取。

### wallfacer doctor

检查 agent 能否在这台电脑上工作：各个文件夹、`.env` 文件、每个账号、运行它的模型的程序和程序的版本、所选的模型，以及 git。`wallfacer env` 是它的别名。

```
wallfacer doctor [flags]
```

标有 `[ok]` 的行没有问题，标有 `[!]` 的需要修复，标有 `[ ]` 的表示缺少但并不需要。有一个账号就够了，所以只有未选择账号时 agent 使用的那个账号才可能标为 `[!]`。密钥只显示一部分。

### wallfacer auth

把这台电脑连接到[服务器](#wallfacer-web)，或在 latere.ai 登录。

```
wallfacer auth login --server <address>    # 加入服务器上的一个组织
wallfacer auth login                       # 在 latere.ai 登录
wallfacer auth logout --server <address>   # 退出这个服务器上的组织
wallfacer auth logout                      # 退出所有组织，并退出 latere.ai 的登录
wallfacer auth whoami                      # 输出你在各处的身份
```

两种登录方式都会在浏览器中打开一个页面，在那里确认。第一种可以重复使用，以加入[多个组织](team.md#several-organizations)。在[设置 › 组织](#organizations)中可以完成同样的操作，不需要终端。

| 参数 | 命令 | 说明 |
|---|---|---|
| `-server <address>` | `login` | 要连接的服务器，例如 `https://wallfacer.example.com` |
| `-name` | `login -server` | 服务器上显示的这台电脑的名称。默认为电脑自己的名称 |
| `-server <address>` | `logout` | 只退出这个服务器上的组织，保留 latere.ai 的登录 |
| `-no-browser` | `login` | 只输出页面的地址，不打开页面 |
| `-home`、`-env-file` | 全部 | 要连接的 Wallfacer 的文件夹和环境变量文件，与 `wallfacer run` 相同 |
| `-org <id>`、`-personal` | `login`（latere.ai） | 以组织或个人的身份登录，默认为个人。只有[评论](plan.md#with-an-account-at-latereai)需要组织。`whoami` 会列出组织的 ID |
| `-auth-url`、`-client-id`、`-scopes` | `login`（latere.ai） | 另一个同类服务的地址、它的客户端，以及要请求的权限。默认值是 `AUTH_URL` 和 `AUTH_CLIENT_ID`，与 [`wallfacer run`](#sign-in-oidc) 相同 |

`whoami` 会询问每个服务器，这台电脑是否仍然连接，并向 latere.ai 查询登录的是谁。

一台电脑在 latere.ai 只有[一个登录](getting-started.md#signing-in)，控制台和 `latere` 命令也使用它。`login` 会显示一个验证码，并打开 latere.ai 的页面，在那里确认它。

### wallfacer web

启动供多人使用的服务器。成员用已有的账号登录，加入组织，并连接自己的电脑，每台电脑上都运行着自己的 Wallfacer。[设计文档的评论](comments.md#in-a-team)通过服务器传递，[团队共享的看板](team.md)也保存在服务器上。服务器不运行任务。怎样搭建服务器，见[规划](plan.md#running-a-server)。

```
wallfacer web [flags]
wallfacer web backup [file]
wallfacer web restore <file>
```

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `-addr` | `WALLFACERD_ADDR` | `:8080` | 监听地址 |

它只从环境变量读取设置，不读取 `~/.latere/.env`：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `WALLFACER_DATABASE_URL` | | 保存成员、组织、电脑、看板和评论的 PostgreSQL 数据库。没有设置时，这些内容只保存在内存中，重启后会丢失 |
| `WALLFACER_DATABASE_POOL_URL` | | 数据库前面的连接池的地址（如果有）。`WALLFACER_DATABASE_URL` 仍然是数据库本身的地址 |
| `WALLFACER_BACKUP_DIR` | | 存放[每日备份](#backup-of-a-server)的文件夹 |
| `WALLFACER_URL`、`WALLFACER_SIGNIN…` | | 成员怎样登录，见[下文](#signing-in)。没有设置时，服务器只传递拥有 latere.ai 账号的人的评论，它的页面会说明需要设置什么 |

[在 latere.ai 登录](plan.md#with-an-account-at-latereai)的电脑也可以连接。下面的变量决定服务器接受这些电脑的哪些登录：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `AUTH_AUDIENCE` | `AUTH_CLIENT_ID`，或 `wallfacer` | 登录令牌必须签发给谁。这个值要与连接过来的 Wallfacer 使用的一致；它们没有设置 `AUTH_AUDIENCE` 或 `AUTH_CLIENT_ID` 时，使用的是 `wallfacer` |
| `AUTH_URL` | `https://auth.latere.ai` | 负责登录的服务 |
| `AUTH_JWKS_URL` | 由 `AUTH_URL` 得出 | 这个服务的公钥的地址 |
| `AUTH_ISSUER` | | 登录令牌必须由谁签发；留空时不检查 |

请把服务器放在代理后面，由代理提供 HTTPS，并允许 WebSocket 连接通过。

#### 备用的第二个进程

`wallfacer web` 可以用相同的 `WALLFACER_DATABASE_URL` 和相同的设置运行两个，例如在两台电脑上。其中一个提供服务，另一个备用。第一个停止、崩溃或失去与数据库的连接时，备用的会在大约 1 秒内接手。如果第一个所在的电脑突然消失，没有任何通知，则需要 20 秒；使用 PostgreSQL 13 或更早的版本时，需要的时间会长得多。已连接的电脑和打开的页面会自动重新连接。

| 地址 | 提供服务的进程 | 备用的进程 |
|---|---|---|
| `/readyz` | 200 | 503，并给出原因 |
| `/livez` | 200 | 200 |
| 其他所有地址 | 正常 | 503 |

请让代理把请求发送到 `/readyz` 返回 200 的进程。是否需要重新启动某个进程，由 `/livez` 判断。

最后启动的进程提供服务。要更新服务器，请启动新版本，等它的 `/readyz` 返回 200，再停止旧版本。v0.8.0 或更早版本的服务器不能备用，启动新版本之前要先停止它。

没有数据库时，不要运行第二个进程，否则两个进程会各有自己的成员和评论。

#### 服务器的备份

`wallfacer web backup` 把整个数据库写入一个文件，服务器可以继续运行。这个命令与服务器一样，从 `WALLFACER_DATABASE_URL` 得到数据库。没有给出名称时，文件写入当前文件夹。已有的文件不会被替换。

要每天备份，请把 `WALLFACER_BACKUP_DIR` 设为只供这台服务器使用的文件夹。最近的 7 个备份会保留。备份失败时，日志中会有记录，服务器会在 1 小时后重试。

要恢复备份：

1. 新建一个空的数据库，把 `WALLFACER_DATABASE_URL` 设为它的地址。
2. 运行 `wallfacer web restore <file>`。请在服务器使用这个数据库之前完成：如果数据库中已有服务器的表，命令会拒绝执行。
3. 用这个数据库启动服务器。

所有内容都会回到备份时的状态。成员保持登录，他们的电脑保持连接。备份之后的更改会撤销：备份之后被移出组织的人会重新成为成员，需要再移除一次。

更新之前的备份可以用新版本恢复，较新版本的备份则可能被旧版本拒绝。如果恢复失败，数据库仍然是空的。

文件中有姓名、邮箱地址、评论和任务的内容，并且没有加密。只有运行命令的用户可以读取它。它不能用来登录任何账号：登录、邀请和已连接的电脑，在文件中都只有哈希值。服务器的设置，例如登录服务的密钥，不在文件中。成员保存在自己电脑上的内容，在[他们自己的备份](backup.md)中。

#### 登录

成员用已有的账号登录服务器。Google 和 GitHub 可以直接按名称使用；其他支持 OpenID Connect 的服务也可以使用，例如 Keycloak、Entra ID、Okta 或 latere.ai。可以同时开启多个服务，每个服务有一个按钮。

| 变量 | 默认值 | 说明 |
|---|---|---|
| `WALLFACER_URL` | | 成员打开服务器的地址，例如 `https://wallfacer.example.com`。登录服务会让浏览器返回这个地址，邀请链接也以它开头 |
| `WALLFACER_SIGNIN` | | 用来登录的服务，按按钮的顺序排列：`google`、`github`，或自己取的、由字母和数字组成的名称，例如 `company` |
| `WALLFACER_SIGNIN_<SERVICE>_CLIENT_ID` | | 服务提供的客户端 ID |
| `WALLFACER_SIGNIN_<SERVICE>_CLIENT_SECRET` | | 服务提供的客户端密钥（如果有）。Google 和 GitHub 总是会提供 |
| `WALLFACER_SIGNIN_<SERVICE>_ISSUER` | Google 的地址，或 `https://github.com` | 服务的地址，必须以 `https://` 开头。对于 GitHub，只有使用 GitHub Enterprise Server 时才需要设置 |
| `WALLFACER_SIGNIN_<SERVICE>_NAME` | `Google`、`GitHub`，或你取的名称 | 按钮上的名称 |

例如：

```
WALLFACER_URL=https://wallfacer.example.com
WALLFACER_SIGNIN=google,github,company
WALLFACER_SIGNIN_GOOGLE_CLIENT_ID=…
WALLFACER_SIGNIN_GOOGLE_CLIENT_SECRET=…
WALLFACER_SIGNIN_GITHUB_CLIENT_ID=…
WALLFACER_SIGNIN_GITHUB_CLIENT_SECRET=…
WALLFACER_SIGNIN_COMPANY_ISSUER=https://login.example.com
WALLFACER_SIGNIN_COMPANY_CLIENT_ID=…
WALLFACER_SIGNIN_COMPANY_NAME=Example Inc.
```

如果缺少某项设置，或者设置有误，服务器不会启动，并会指出是哪一项。`WALLFACER_DATABASE_URL` 中的数据库无法使用时，服务器也不会启动，因为它不认识任何成员。不带 `https://` 的地址也可以使用，但网络中的其他人可能会截获登录，所以只适合用来试用服务器。

登录时只请求姓名、邮箱地址和头像，不请求访问成员在那里的任何内容。邮箱地址会显示给同一组织的成员，但不用来识别身份：用两个服务登录的人有两个账号，除非在**账号 › 登录方式**中添加第二个服务。

**登录服务允许的每个人都可以登录**。新成员会得到自己的组织，在受到邀请之前看不到其他组织。要限制哪些人可以登录，请在登录服务中设置，方法如下。

##### 在 Google 注册

1. 打开 [Google Cloud 控制台](https://console.cloud.google.com/auth/clients)，选择或创建一个项目，并按要求设置同意屏幕。**内部**只允许所属 Google Workspace 中的成员登录。**外部**在应用发布后允许所有 Google 账号登录，在此之前只允许列出的测试用户。
2. 在**客户端**中，选择**创建客户端**，类型选择 **Web 应用**。
3. 在**已获授权的重定向 URI** 中，输入 `<WALLFACER_URL>/signin/google/callback`，例如 `https://wallfacer.example.com/signin/google/callback`。
4. 把客户端 ID 和客户端密钥复制到设置中。

不带 `https://` 的地址，Google 只接受 `localhost`。

##### 在 GitHub 注册

OAuth app 和 GitHub App 都可以使用。在个人账号或组织中，打开 **Settings › Developer settings**。

- **OAuth app**：选择 **OAuth Apps › New OAuth app**。在 **Homepage URL** 中输入服务器的地址，在 **Authorization callback URL** 中输入 `<WALLFACER_URL>/signin/github/callback`。所有 GitHub 账号都可以登录。
- **GitHub App**：选择 **GitHub Apps › New GitHub App**。在 **Homepage URL** 中输入服务器的地址，在 **Callback URL** 中输入 `<WALLFACER_URL>/signin/github/callback`。关闭 **Webhook** 下的 **Active**，不添加任何权限。**Only on this account** 只允许拥有这个应用的组织的成员登录，**Any account** 允许所有 GitHub 账号登录。

然后选择 **Generate a new client secret**，把生成的密钥和客户端 ID 复制到设置中。GitHub App 还会显示 App ID，那是另一个编号，在这里不能使用。

GitHub 只提供在个人资料中公开的邮箱地址。没有公开时，邮箱地址为空。

##### 在其他服务注册

为 Web 应用创建一个使用授权码流程（*authorization code*）的客户端，把 `<WALLFACER_URL>/signin/<service>/callback` 作为重定向地址输入，其中 `<service>` 换成 `WALLFACER_SIGNIN` 中的名称。签发者是一个地址，在它后面加上 `/.well-known/openid-configuration`，就是这个服务的配置。

## 环境变量

变量从哪里读取，取决于它的用途：

| 变量 | 读取位置 |
|---|---|
| 凭据、模型和运行参数，以及 `WALLFACER_SERVER_API_KEY` | 只从 `~/.latere/.env` |
| `AUTH_…` 和 `WALLFACER_COORDINATION…` | 先从启动 Wallfacer 的环境，再从文件 |
| 其他运维变量，以及[命令行参数](#flags-as-environment-variables)的变量 | 只从环境 |

Agent 会得到文件和环境中的变量，但不包括 `WALLFACER_SERVER_API_KEY`、`AUTH_CLIENT_SECRET` 和 `AUTH_COOKIE_KEY`。

### 凭据和模型

| 变量 | 说明 |
|---|---|
| `WALLFACER_MODEL` | 默认模型：`opus`、`gpt-6.2-sol`、`ollama/qwen3-coder`，或者用账号的名称（`latere`、`claude`、`openai`、`grok`、`others`）表示它的默认模型。Latere 的模型在前面加上 Latere 的名称：`latere/anthropic/claude-opus-5.6`。`latere/quick`、`latere/thorough` 和 `latere/sustained` 是 [latere.ai 的 agent](#the-agent-at-latereai)。其他服务商的模型用 OpenCode 运行，没有安装 OpenCode 时用 Pi；`pi:ollama/qwen3-coder` 总是使用 Pi，单独的 `pi:` 表示 Pi 的默认模型。[设置 › 模型](#models)会设置这个变量和下面两个 |
| `WALLFACER_REVIEW_MODEL` | 用于评审的模型；留空时使用默认模型 |
| `WALLFACER_SMALL_MODEL` | 用于标题、总结和提交说明的模型；留空时使用同一账号的小模型（`haiku`、`gpt-6-luna`），没有小模型时使用默认模型 |
| `CLAUDE_CODE_OAUTH_TOKEN` | 用 `claude setup-token` 得到的 Claude OAuth 访问令牌；优先于 API 密钥 |
| `ANTHROPIC_API_KEY` | Anthropic API 密钥 |
| `ANTHROPIC_AUTH_TOKEN` | 用于网关的 Bearer 访问令牌。设置页面不显示它 |
| `ANTHROPIC_BASE_URL` | 自定义的 Anthropic 兼容接口地址 |
| `OPENAI_API_KEY` | OpenAI API 密钥；在这台电脑上已登录 Codex 时不需要。Codex 得到的变量名是 `CODEX_API_KEY` |
| `OPENAI_BASE_URL` | 自定义的 OpenAI 兼容接口地址 |
| `LATERE_API_KEY` | Latere 平台的 API 密钥 |
| `LATERE_BASE_URL` | Latere 模型的另一个地址；留空时使用 `https://api.latere.ai/v1/models` |
| `LATERE_AGENTS_URL` | [latere.ai 的 agent](#the-agent-at-latereai) 的另一个地址；留空时使用 `https://api.latere.ai` |
| `XAI_API_KEY` | 用于 Grok Build 的 xAI API 密钥；运行过 `grok login` 后不需要 |
| `OPENCODE_SERVER_PASSWORD` | 预留给以后连接 OpenCode 服务器的功能 |

没有指定具体模型时，`claude` 或 `openai` 表示哪个模型：

| 变量 | 说明 |
|---|---|
| `CLAUDE_DEFAULT_MODEL`、`CODEX_DEFAULT_MODEL` | Claude 和 OpenAI 的默认模型 |

### 运行参数

| 变量 | 默认值 | 说明 |
|---|---|---|
| `WALLFACER_MAX_PARALLEL` | `3` | 一个工作区同时运行多少个任务 |
| `WALLFACER_MAX_CHECKS` | `2` | 同时运行多少个[钩子](workspaces.md#hooks)命令 |
| `WALLFACER_MAX_AGENTS` | `8` | 所有工作区合计同时运行多少个 agent。超出的会等待；运行的任务达到这个数量时，不会[自动开始](automation.md)新任务。`0` 表示不限 |
| `WALLFACER_AGENT_NICE` | | Agent 进程的 nice 值；负数表示不使用 |
| `WALLFACER_AGENT_SESSION_WINDOW_DAYS` | `30` | 统计会话费用时默认的时间范围，单位为天；0 表示全部时间 |
| `WALLFACER_HOST_CLAUDE_BINARY` | 在 `PATH` 中查找 | 程序 `claude` 的位置；其他程序的变量名，中间一段相应地是 `_CODEX_`、`_GROK_`、`_OPENCODE_` 或 `_PI_` |
| `WALLFACER_TERMINAL_ENABLED` | `true` | 控制台中的终端面板；设为 `false` 时关闭 |
| `WALLFACER_KEEP_AWAKE` | `true` | Wallfacer 运行时防止电脑睡眠；设为 `false` 时允许睡眠 |
| `WALLFACER_CONNECT_LATERE` | `false` | Wallfacer 运行期间保持这台电脑与 latere.ai 的连接，供[它的 agent](#the-agent-at-latereai) 使用。由**设置 › 模型**中的开关设置，打开之前会请你确认 |
| `WALLFACER_LOOK_FOR_UPDATES` | `true` | 每天向 GitHub 查询一次是否有新版本；设为 `false` 时从不查询 |
| `WALLFACER_NOTIFY_WAITING` | `false` | 有工作等待处理时通知；[设置 › 通知](#notifications)会设置这个变量和下面三个 |
| `WALLFACER_NOTIFY_FAILING` | `false` | 分支的检查开始失败时通知 |
| `WALLFACER_NOTIFY_PRODUCTION` | `false` | 线上出现新的错误，或者某个地址无法访问时通知 |
| `WALLFACER_NOTIFY_DAY` | | 发送每日摘要的时间和星期几，0 表示星期日，例如 `08:30 1,2,3,4,5`。没有写星期几时，每天发送 |
| `WALLFACER_GITHUB_CLIENT_ID` | | 用于连接的 GitHub 应用的客户端 ID；[设置 › 连接](#github)会设置这个变量和下面两个 |
| `WALLFACER_GITHUB_APP` | | 这个应用在 GitHub 页面网址中的名称 |
| `WALLFACER_GITHUB_URL` | `https://github.com` | GitHub Enterprise Server 的地址 |

### 运维

| 变量 | 默认值 | 说明 |
|---|---|---|
| `WALLFACER_SERVER_API_KEY` | 自动生成，保存在 `~/.latere/server-api-key` | API 请求必须带有 `Authorization: Bearer <key>`。登录不能代替密钥。[登录服务签发的令牌](#sign-in-oidc)可以代替，但只适用于同一台电脑上的客户端。SSE 接口接受 `?token=`。没有设置密钥时，首次启动会生成一个，并把文件路径写入日志；`wallfacer status` 和端到端测试的脚本从这个文件读取密钥。浏览器只有通过本机的回环连接，才能从页面得到密钥，所以其他电脑上的客户端需要打开一次 `http://<host>:<port>/?token=<key>` |
| `WALLFACER_DRIFT_TESTER` | 关闭 | 实验性的设计文档偏差检查：任务完成后，由一个 agent 判断关联的设计文档是已完成还是已过时，而不是直接标为完成 |
| `WALLFACER_TOMBSTONE_RETENTION_DAYS` | `7` | 已删除的任务在回收站中可以恢复的天数 |
| `WALLFACER_MAX_TURN_OUTPUT_BYTES` | `8388608` | 每一轮输出的上限；超出的部分会截断（0 表示不限） |
| `WALLFACER_CONTAINER_CB_THRESHOLD` | `5` | 连续多少次未能启动 agent 后触发熔断，暂停启动 |
| `WALLFACER_CONTAINER_CB_OPEN_SECONDS` | `30` | 触发熔断后，过多少秒再次尝试 |
| `WALLFACER_WORKTREE_GC_INTERVAL` | `24h` | 多久清理一次：移除没有任务需要的工作副本，并删除 7 天未使用的文件（例如 `6h`） |
| `WALLFACER_FLOWS_DIR` | `~/.latere/flows` | 存放用户创建的工作流定义的文件夹；启动时加载，与内置的合并，文件夹有变化时重新加载 |
| `WALLFACER_AGENTS_DIR` | `~/.latere/agents` | 存放用户创建的 agent 定义的文件夹；加载和重新加载的方式相同 |
| `WALLFACER_PROMPT_HISTORY_LIMIT` | | 任务保留多少个以前版本的内容 |
| `WALLFACER_RETRY_HISTORY_LIMIT` | | 每个任务最多保留多少条重试记录 |
| `WALLFACER_COORDINATION_URL` | | 在拥有 latere.ai 账号的人之间共享[设计文档的评论](plan.md#with-an-account-at-latereai)的服务器地址，`wss://<host>/api/coordination/ws`。电脑加入[组织](#organizations)后，它不起作用 |
| `WALLFACER_COORDINATION` | 开启 | 设为 `0` 时，Wallfacer 不会连接服务器，直到有人在[设置 › 组织](#organizations)中开启 |

### 登录（OIDC）

[在 latere.ai 登录](getting-started.md#signing-in)不需要设置这些变量。它们用于另一个同类的登录服务，也用于凭该服务签发的令牌调用 API 的程序：设置了其中一个变量或 `WALLFACER_COORDINATION_URL` 之后，`wallfacer run` 才接受这样的令牌。这些变量是 `AUTH_URL`、`AUTH_CLIENT_ID`、`AUTH_CLIENT_SECRET`、`AUTH_REDIRECT_URL`、`AUTH_COOKIE_KEY`、`AUTH_AUDIENCE`（API 的访问令牌必须签发给谁，默认为客户端 ID）、`AUTH_ISSUER` 和 `AUTH_JWKS_URL`。没有设置的变量会按 Wallfacer 在 latere.ai 的公开客户端填写，这个客户端没有密钥。

`AUTH_REDIRECT_URL` 是登录后浏览器返回的地址，默认为 `http://localhost:<port>/callback`，其中的端口是要求监听的端口。只有登录服务不提供验证码时才会用到它。如果 Wallfacer 使用其他端口，无论是你指定的，还是因为端口已被占用，`/login` 都会返回错误 `redirect_sign_in_unavailable`，控制台会说明可以怎样登录。如果明确设置了 `AUTH_REDIRECT_URL`，则无论服务器使用哪个端口，都按设置的值使用。如果登录服务支持用验证码登录程序，例如 latere.ai，则任何端口都可以。

### 用环境变量代替参数

`LOG_FORMAT`、`LOG_LEVEL`、`ADDR`、`WALLFACER_HOME`、`DATA_DIR` 和 `ENV_FILE` 分别代替 `wallfacer run` 的参数 `-log-format`、`-log-level`、`-addr`、`-home`、`-data` 和 `-env-file`。其他有同名参数的命令也读取这些变量。

## 文件和位置

使用 `-home` 或 `WALLFACER_HOME` 时，由那个文件夹代替 `~/.latere`。

在 0.8.0 及更早的版本中，这个文件夹是 `~/.wallfacer`。如果已经有这个文件夹，首次执行 `wallfacer run` 会把它改名为 `~/.latere`，并在原处留下一个链接，所以脚本、未完成的任务和旧版本仍能找到它。如果无法这样做，例如 Windows 只在开发者模式下允许创建链接，Wallfacer 会继续使用 `~/.wallfacer`，并在启动时说明原因。

| 路径 | 内容 |
|---|---|
| `~/.latere/.env` | 凭据和运行设置 |
| `~/.latere/data/` | 任务看板的状态和事件，以及[笔记](notes.md) |
| `~/.latere/workspaces.json` | 工作区的定义 |
| `~/.latere/hook-trust.json` | 你允许了哪些[仓库中的钩子](workspaces.md#hooks-in-the-repository)。它不在任何备份中 |
| `~/.latere/worktrees/` | 任务的[工作副本](workspaces.md#the-working-copy-of-a-task) |
| `~/.latere/prompts/` | 你更改过的[指令](#instructions) |
| `~/.latere/agent-sessions/` | 对话和规划的会话历史 |
| `~/.latere/github.secret` | GitHub 的连接（不在钥匙串中时） |
| `~/.latere/devices.json` | 可以使用控制台的[其他设备](other-devices.md)，不含它们的密钥 |
| `~/.latere/linear.secret` | Linear 的密钥（不在钥匙串中时） |
| `~/.latere/slack.secret` | Slack 中接收通知的网址（不在钥匙串中时） |
| `~/.latere/server.json` | 这台电脑加入的组织、它们的服务器，以及加入时使用的身份 |
| `~/.latere/server-….secret` | 每个组织的访问令牌（不在钥匙串中时） |
| `~/.latere/calendars/` | 自己的日程、为它们安排的工作，以及从已连接的日历中读取的内容 |
| `~/.latere/calendar-….secret` | 日历的地址和 Google 的连接（不在钥匙串中时） |
| `~/.latere/notices.json` | 最近 2 周的通知，显示在[收件箱](inbox.md)中 |
| `~/.latere/recording.json` | 录音怎样转写，以及保留多久 |
| `~/.latere/speech-service.secret` | 转写服务和它的密钥（不在钥匙串中时） |
| `~/.latere/backup.json` | [备份](backup.md)的文件夹，以及最近几次备份的结果 |
| `~/.latere/before-restore-…/` | 恢复备份时被替换的内容。可以删除 |
| `~/.latere/before-migration-…/` | [更新](#after-an-update)时转换过的内容，保持原样。可以删除 |
| `~/.latere/format.json`、`~/.latere/data/format.json` | 文件以哪种格式保存 |
| `~/.latere/moved.json` | 这个文件夹移动之前的位置（移动过时才有） |
| `~/.latere/server.lock` | 防止在 Wallfacer 运行时恢复备份 |
| `~/.latere/data/running/` | 哪个 Wallfacer 正在使用这些任务，以及它运行时的地址 |
| `~/.latere/latere-organizations.json` | 当前用户在 latere.ai 上的组织的名称 |
| `~/.latere/processes/` | 当前正在运行的 agent，用来保证 Wallfacer 被强制结束后，它们不会继续运行 |
| `~/.latere/tmp/` | Wallfacer 运行时的临时文件。如果它被强制结束，下次启动时会删除 |
| `~/.config/latere/auth-token.json` | latere.ai 的登录信息，与 `latere` 命令共用。可以用 `XDG_CONFIG_HOME` 指定代替 `~/.config` 的文件夹，用 `LATERE_AUTH_TOKEN_FILE` 指定另一个文件 |

### 更新之后

如果新版本以另一种格式保存内容，首次启动时会转换一次任务、对话和设置。用 `-data` 或 `DATA_DIR` 设置的、在 `~/.latere` 以外存放任务的文件夹，会在首次用它启动时转换。

每个更改过的文件都会按原样保留在同一文件夹的 `before-migration-` 加时间的文件夹中。确认一切正常后，可以删除它。

启动新版本之前，请先停止旧版本。旧版本还在同一地址运行时，新版本不会启动。

如果有内容无法转换，Wallfacer 不会启动，并会指出是哪个文件。修复后再次启动即可，已经转换的内容保持不变。

要回到旧版本：

1. 停止 Wallfacer。
2. 把 `before-migration-…` 中的内容复制回原处。其中的设置只包含更改过的行，请把它们加到 `.env` 中。
3. 删除 `~/.latere` 和 `~/.latere/data` 中的 `format.json`，这样下次更新会重新转换文件。
4. 安装并启动旧版本。

更新后继续进行过的任务和对话，会回到更新之前的状态。

从 0.8.0 或更早的版本更新时，已经开始的任务的[工作副本](workspaces.md#the-working-copy-of-a-task)也会转换，旧版本无法继续处理它们。回到旧版本之前，请先验收或取消这些任务。

## 快捷键

按 `?` 可以查看这份列表。正在输入框中输入，或者打开了对话框时，不带 `Cmd` 或 `Ctrl` 的按键不起作用。

### 所有页面

| 按键 | 操作 |
|---|---|
| `Cmd+K` / `Ctrl+K` | 搜索和运行命令 |
| `Cmd+Shift+O` / `Ctrl+Shift+O` | 新对话 |
| `Cmd+,` / `Ctrl+,` | 设置 |
| `` Ctrl+` `` | 打开或关闭终端 |
| `?` | 快捷键列表 |
| `n` | 新建任务 |
| `e` | 文件 |
| `p` | 在看板和规划之间切换 |
| `c` | 打开或关闭对话 |
| `Escape` | 关闭最上层的内容 |

### 在搜索中

| 按键 | 操作 |
|---|---|
| 上、下 | 选择一行 |
| `Enter` | 打开这一行 |
| 左、右 | 更改类型，光标需要在文字的相应一端 |
| `Alt+Enter` | 这一行的其他操作 |

### 在看板上

| 按键 | 操作 |
|---|---|
| `/` | 筛选任务 |

### 在文件页面

| 按键 | 操作 |
|---|---|
| `Cmd+S` / `Ctrl+S` | 保存打开的文件 |

### 在白板页面

| 按键 | 操作 |
|---|---|
| `Cmd+S` / `Ctrl+S` | 立即保存白板 |

焦点在白板中时，其他按键由白板使用，见[白板](whiteboard.md#keys)。

### 在获得焦点的卡片上

| 按键 | 操作 |
|---|---|
| `Enter` | 打开任务 |
| 方向键 | 移到下一张卡片 |
| `Option+↑` / `Alt+↑` | 在待办中上移 |
| `Option+↓` / `Alt+↓` | 在待办中下移 |
| `s` | 开始 |
| `d` | 合并 |
| `r` | 继续或重试 |
| `p` | 规划 |

### 在规划中

| 按键 | 操作 |
|---|---|
| `d` | 派发打开的设计文档 |
| `b` | 拆分打开的设计文档 |

### 编辑文字时

| 按键 | 操作 |
|---|---|
| `Enter` | 在对话中或任务中发送消息，见设置中的**发送按键**。`Shift+Enter` 换行 |
| `Cmd+Enter` / `Ctrl+Enter` | 保存或发送 |
| `Cmd+B` / `Ctrl+B` | 粗体 |
| `Cmd+I` / `Ctrl+I` | 斜体 |
| `Cmd+Shift+X` / `Ctrl+Shift+X` | 删除线 |
| `Cmd+E` / `Ctrl+E` | 代码 |
| `Cmd+Shift+U` / `Ctrl+Shift+U` | 链接 |
| `Cmd+Shift+7` / `Ctrl+Shift+7` | 编号列表 |
| `Cmd+Shift+8` / `Ctrl+Shift+8` | 项目符号 |
| `Cmd+Shift+9` / `Ctrl+Shift+9` | 引用 |
| `Tab`、`Shift+Tab` | 光标在列表项开头时：缩进到上一项之下，或取消缩进 |

## 相关页面

- [快速开始](getting-started.md)：安装和首次运行。
- [基本概念](concepts.md)：各个概念，以及它们怎样配合。
- [自动](automation.md)：开关、重试和限制。
- [Agent 和工作流](agent-graph.md)：创建自己的 agent 和工作流，并为每个选择模型。
- [工作区](workspaces.md)：文件夹的组合，以及每个工作区的设置。
- [架构](../../internals/architecture.md)（英文）：内部结构，写给参与开发的人。
