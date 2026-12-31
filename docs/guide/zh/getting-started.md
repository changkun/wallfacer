# 快速开始

本页带你完成安装，让 agent 回答关于项目的第一个问题，再完成第一个任务，大约需要 10 分钟。

## 准备工作

- macOS、Linux 或 Windows。
- **Git**。没有使用 git 的文件夹也可以，但不能使用分支、合并和推送。在 Windows 上，请安装 [Git for Windows](https://gitforwindows.org)：使用 Latere 的 API 密钥时，agent 通过它自带的 shell 运行命令。
- **一个账号**，agent 通过它使用模型。如果用 Latere 的 API 密钥，不需要安装其他程序。使用大多数其他账号时，Wallfacer 会调用服务商自己的程序：

| 账号 | 需要安装的程序 |
|---|---|
| Latere，使用 API 密钥 | 无 |
| Latere，使用登录（macOS 或 Linux） | `latere` 命令，见 [latere.ai 的 agent](configuration.md#the-agent-at-latereai) |
| Claude，使用订阅或 API 密钥 | Claude Code：`npm i -g @anthropic-ai/claude-code` |
| OpenAI，使用 ChatGPT 套餐或 API 密钥 | Codex：`npm i -g @openai/codex` |
| Grok Build | 终端版 [Grok Build](https://docs.grok.com/build/overview) |
| Google、xAI 和其他服务商，或这台电脑上的模型 | [OpenCode](https://opencode.ai/docs/) 或 [Pi](https://pi.dev) |

其他账号可以以后再添加。连接账号之后，只需要选择模型，见[配置](configuration.md#models)。

## 安装

```bash
curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh
```

脚本会把最新版本安装到 `/usr/local/bin`。如果没有写入权限，则安装到 `~/.local/bin`。要安装到其他文件夹，请设置 `WALLFACER_INSTALL_DIR`；要安装其他版本，请设置 `WALLFACER_VERSION`。也可以从[发布页面](https://github.com/changkun/wallfacer/releases)下载程序。它只有一个文件，控制台和这份指南都在里面：把它重命名为 `wallfacer`（Windows 上是 `wallfacer.exe`），移到 `PATH` 中的一个文件夹，在 Linux 和 macOS 上还要用 `chmod +x` 设为可执行。

要更新，请先停止 Wallfacer，再运行一次同样的命令，然后重新启动。任务和设置都会保留。有新版本时，[设置 › 这台电脑](configuration.md#this-computer)会显示提示，并给出更新命令，命令中已写好 Wallfacer 所在的文件夹。

## 启动

```bash
wallfacer run
```

控制台会在浏览器中打开，地址是 `http://localhost:8080`。`-addr :9090` 可以换一个端口，`-no-browser` 则不打开浏览器。如果遇到问题，可以运行 `wallfacer doctor` 检查配置：带 `[!]` 的行是需要修复的问题，带 `[ ]` 的行是缺少的可选项。

1. **打开文件夹**，agent 会在里面工作。如果在项目的文件夹中启动 Wallfacer，第一个页面会显示这个文件夹和它的分支，点击**打开**即可。如果账号已经连接，agent 随后会浏览项目，并在[对话](chat.md)中建议 3 个任务。**其他文件夹**用来打开另一个文件夹，这时不会启动 agent。打开的文件夹会成为第一个[工作区](workspaces.md)，以后还可以添加更多文件夹和工作区。
2. **连接账号**。如果这台电脑上已经在使用服务商的程序，Wallfacer 会直接使用它的登录信息，可以跳过这一步。**设置 › 模型**中每个账号占一行，点击它可以登录、输入 API 密钥，或者查看怎样安装缺少的程序。**测试**会向 agent 提一个简短的问题，并告诉你这个账号是否可用。

## 第一个回答

控制台打开后，显示的是第一个[项目](projects.md)的页面，里面有一个对话。可以问一个关于项目的问题，也可以点击输入框下方的建议：

- **介绍项目**：说明项目的用途，画出它的组成部分，并指出从哪里看起。
- **查找缺陷**：找出一个真实存在的缺陷，并说明是怎样得出这个结论的。
- **下一步**：列出 3 件值得做的事，并说明理由。
- **评审更改**：有未提交的更改时才会出现。

回答中的文件名都是链接。如果有需要修改的地方，agent 会在回答下方建议任务。点击**开始**，就会有一个 agent 在项目的副本中完成这个任务，这一行随后会显示进展。点击这一行可以查看更改。

## 编写自己的第一个任务

![看板](images/board.png)

1. 打开**看板**，按 `n`，写下要做的事。像告诉同事那样写：哪里有问题，在什么位置，怎样判断已经改好。输入 `@` 可以选择项目中的文件。
2. 点击输入框中的**待办**，选择**立即**，再点击**开始**。Wallfacer 会为这个任务创建一份项目副本，并在其中启动 agent。原来的文件不会改变。
3. 打开卡片查看过程，**活动**会显示每一个步骤。
4. Agent 完成后，卡片会移到**等待处理**。这时查看**更改**。如果有不对的地方，点击行号就能评论这一行，也可以给 agent 发消息，它会从停下的地方继续。**评审**会让另一个 agent 检查结果。
5. 点击**合并**。更改会提交并合并到本地分支。看板会显示本地分支领先远程分支多少个提交，旁边的按钮可以推送它们。

如果任务失败，卡片上会写明原因，可以用**继续**或**重试**再试一次。

## 登录

以上功能都不需要登录，Wallfacer 也不会要求你登录。要和其他人共享[设计文档的评论](comments.md#in-a-team)，或者和团队共用看板，请把这台电脑连接到团队中某个人运行的服务器：在**设置 › 组织**中输入它的地址。具体步骤见[连接服务器](plan.md#connecting-to-a-server)。

如果有 latere.ai 的账号，可以从侧边栏底部的菜单登录：那里会显示一个验证码，在 latere.ai 的页面上确认它。如果不打开控制台，请在终端中运行 `wallfacer auth login`。登录后，不需要 API 密钥，就可以让 [latere.ai 的 agent](configuration.md#the-agent-at-latereai) 完成任务。

一台电脑只有一个登录。控制台、`wallfacer auth login` 和 `latere` 命令共用它，在其中一处登录或退出，其他几处也随之改变。**退出登录**只结束登录；`latere logout` 还会断开这台电脑与 Latere 的连接，并删除 `latere` 命令创建的模型密钥。

无论登录的是谁，都能看到所有工作区。工作区可以属于 latere.ai 上的一个组织：在工作区设置的**团队**中，把它选为**所有者**。

## 数据保存在哪里

Wallfacer 的数据都保存在 `~/.latere/` 中：设置和密钥在 `.env`，任务和它们的历史在 `data/`，项目的副本在 `worktrees/`。其余位置见[配置](configuration.md#files-and-locations)。latere.ai 的登录信息不在这里，它与 `latere` 命令的登录信息是同一份，保存在 `~/.config/latere/` 中。

## 接下来

- [基本概念](concepts.md)：工作区、任务、设计文档和 agent 怎样配合
- [看板](board.md)：任务的全部功能
- [自动](automation.md)：让 Wallfacer 自动开始和合并任务
- [配置](configuration.md)：设置、命令和快捷键
