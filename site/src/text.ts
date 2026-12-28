// The words of the start page and of the frame around every page, in both
// languages. Names of buttons and switches stay as the console shows them.
import type { Doer, StepId, SwitchId } from './steps.ts';

export interface Text {
  lang: 'en' | 'zh-Hans';
  /** Where the start page is, and where the one in the other language is. */
  path: string;
  other: { path: string; name: string; label: string; start: string };
  title: string;
  description: string;
  nav: { guide: string; changelog: string; github: string; theme: string; skip: string };
  copy: { label: string; done: string; failed: string };
  /** Stands behind a link to a page that is only in English. */
  english: string;
  /** The title is two sentences, each on lines of its own. */
  hero: { title: [string, string]; text: string; guide: string; runs: string };
  /** The way of a piece of work. The last step is taken outside of Wallfacer. */
  way: { title: string; text: string; steps: { name: string; text: string }[] };
  film: { title: string; note: string; play: string; pause: string; label: string; parts: { title: string; text: string }[] };
  autonomy: {
    title: string;
    text: string;
    switches: { id: SwitchId; name: string; text: string }[];
    steps: { id: StepId; name: string }[];
    by: Record<Doer, string>;
    left: string;
    /** What a person still does when every switch is on. */
    leftAtLast: string;
    between: string;
  };
  screens: { title: string; list: { picture: string; page: string; name: string; short: string; text: string; alt: string }[]; more: string; read: string; enlarge: string };
  /** What is designed and not built. Each row names its spec, which has to be a draft. */
  planned: { title: string; text: string; rows: { spec: string; name: string; text: string }[] };
  facts: { title: string; rows: { name: string; text: string }[] };
  install: {
    title: string;
    command: { title: string; text: string };
    files: { title: string; text: string; all: string };
    needs: { title: string; list: string[] };
    first: { title: string; steps: { command: string; text: string }[]; next: string };
  };
  footer: { by: string; author: string; guide: string; reference: string; changelog: string; releases: string; license: string };
}

export const REPOSITORY = 'https://github.com/changkun/wallfacer';
export const INSTALL = 'curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh';

const newest = (file: string) => `${REPOSITORY}/releases/latest/download/${file}`;
export const FILES = [
  { name: 'Linux x86-64', url: newest('wallfacer-linux-amd64') },
  { name: 'Linux ARM64', url: newest('wallfacer-linux-arm64') },
  { name: 'Windows x86-64', url: newest('wallfacer-windows-amd64.exe') },
];

export const en: Text = {
  lang: 'en',
  path: '',
  other: { path: 'zh/', name: '中文', label: 'Read this page in Chinese', start: 'Start page in Chinese' },
  title: 'Wallfacer: an autonomous engineering platform',
  description: 'Full autonomy when you trust it, full control when you don’t. Agents take an idea to a spec, to tasks and to code that ships, and you decide which steps run by themselves.',
  nav: { guide: 'Guide', changelog: 'Changelog', github: 'Wallfacer on GitHub', theme: 'Light or dark', skip: 'Go to the content' },
  english: '',
  copy: { label: 'Copy', done: 'Copied', failed: 'Selected, copy it now' },
  hero: {
    title: ['Full autonomy when you trust it.', 'Full control when you don’t.'],
    text: 'Wallfacer is an autonomous engineering platform. Agents plan the work with you, build it, check it and ship it. You decide which of these steps run by themselves, and can look into each one at any time. It is open source and runs on your computer.',
    guide: 'Read the guide',
    runs: 'It works with what you already use:',
  },
  way: {
    title: 'Every step from an idea to a release',
    text: 'Agents write code faster than anyone can read it. So Wallfacer brings the engineering around the code as well: a plan before it, a way to check each task, a review before it lands, and a record of every step.',
    steps: [
      { name: 'Prompt', text: 'Talk an idea through with an agent that reads your code, or begin with the notes of a meeting.' },
      { name: 'Spec', text: 'Write down what to build, as a file in your repository.' },
      { name: 'Task', text: 'Split it into tasks that know what they wait for and how they are checked.' },
      { name: 'Code', text: 'Agents work side by side, each in its own copy of the project.' },
      { name: 'Oversight', text: 'Other agents test and review the change. You read their findings and comment on any line.' },
      { name: 'Ship', text: 'Accepted work lands as your project wants it: by a push or by a pull request.' },
      { name: 'Production', text: 'Release it with a tag, or let each landing start the deployment you already have. An error that your users meet can become the next task.' },
    ],
  },
  film: {
    title: 'One task, from description to merge',
    note: 'Recorded in the console, on the project of a small time tracker. The agent follows a script here, and waiting times are cut.',
    play: 'Play the film', pause: 'Pause the film', label: 'A task is created, an agent works on it, a comment is written on its changes, and they are merged.',
    parts: [
      { title: 'Create a task', text: 'Say what should change and how to check it.' },
      { title: 'An agent works on it', text: 'It has its own copy of the project, on its own branch. Several tasks can run at once; you set how many (one at first).' },
      { title: 'Look at the result', text: 'Comment on a changed line, and the agent goes on from there.' },
      { title: 'Accept it', text: 'Wallfacer commits the work and merges it into your branch.' },
    ],
  },
  autonomy: {
    title: 'Choose how much runs automatically',
    text: 'Seven switches each hand one step to Wallfacer. All of them are off at first, and you turn on the ones you want. Try them here, where two are on already:',
    switches: [
      { id: 'implement', name: 'Implement', text: 'Starts tasks from the backlog while fewer run than you allow' },
      { id: 'test', name: 'Test', text: 'A second agent tests each result' },
      { id: 'review', name: 'Review', text: 'One agent defends the change, others look for faults. Replaces Test; not on Windows yet' },
      { id: 'submit', name: 'Submit', text: 'Accepts finished tasks without asking you. With Test or Review on, only those that passed' },
      { id: 'catchup', name: 'Catch up', text: 'Rebases waiting tasks when your branch has new commits, in repositories with a remote' },
      { id: 'repair', name: 'Repair', text: 'Sends an agent the checks that failed on GitHub, and conflicts of a pull request' },
      { id: 'revise', name: 'Revise', text: 'Sends an agent what the reviews on GitHub ask for' },
    ],
    steps: [
      { id: 'start', name: 'Start the task' }, { id: 'write', name: 'Write the change' }, { id: 'sync', name: 'Bring it up to date' },
      { id: 'check', name: 'Check the result' }, { id: 'accept', name: 'Accept it' }, { id: 'repair', name: 'Repair failed checks' }, { id: 'revise', name: 'Answer reviews' },
    ],
    by: { you: 'You', wallfacer: 'Wallfacer', agent: 'An agent', nobody: 'Nobody' },
    left: 'Left to you:', leftAtLast: 'create the tasks, and look at what failed', between: ', ',
  },
  screens: {
    title: 'What is in the console',
    list: [
      { picture: 'board', page: 'docs/board/', name: 'Board', short: 'Each task is in the column for its state', text: 'What is planned, what runs, what waits for you and what is done. Each card shows the agent, the cost and what the task waits for.', alt: 'The board with its four columns: Backlog, In progress, Waiting and Done' },
      { picture: 'task-changes', page: 'docs/oversight/', name: 'Changes', short: 'Comment on any changed line', text: 'All changed lines of a task. Click one to write to the agent about it.', alt: 'The changed files of a task, line by line' },
      { picture: 'task-preview', page: 'docs/preview/', name: 'Preview', short: 'Try the change before you accept it', text: 'Start your app from the copy that a task works in, and see its page beside the task. Several run at once, each on its own port. When something fails, the output goes to the agent with one click.', alt: 'An open task with the page of its app' },
      { picture: 'shipping', page: 'docs/shipping/', name: 'Shipping', short: 'What is on its way to your users', text: 'Accepted work until it is released: in line, in a pull request with its checks and reviews, on the branch, deployed. Each line says what holds the work up, and has the button for it.', alt: 'Work on its way to main, what is not released yet, and the last releases' },
      { picture: 'production', page: 'docs/shipping/#in-production', name: 'In production', short: 'What is wrong after a release', text: 'Connect the address of your app, Sentry or a command of your own. Each error says which release it came with and which task probably caused it, and becomes a task when you want it repaired.', alt: 'Errors of the released app, with the release and the task that each came with' },
      { picture: 'plan', page: 'docs/plan/', name: 'Plan', short: 'Design documents that become tasks', text: 'A spec is a short design document, a Markdown file in your repository. Write it with an agent, split it, and send the parts to the board as tasks.', alt: 'An open spec beside the list of all specs' },
      { picture: 'plan-map', page: 'docs/plan-map/', name: 'Map of the plan', short: 'Which work waits for which, in one graph', text: 'All specs and tasks in one graph. The arrows show which work has to wait for which.', alt: 'A graph of specs and tasks, with the longest chain marked' },
      { picture: 'agents', page: 'docs/agent-graph/', name: 'Agents', short: 'Agents that work together and check each other', text: 'Say what an agent should be good at, and get a first draft of it. Join agents to a workflow on a drawing: who works first, who works at the same time, and who sends the work back until it holds. Try it at once, and see how each agent does.', alt: 'The drawing of a workflow in which a tester sends the work back, and its last runs' },
      { picture: 'schedule', page: 'docs/schedule/', name: 'Schedule', short: 'Your events, and work that starts at a time', text: 'What is coming, in one list: your events with their reminders, tasks that start later, and routines that repeat, for example a check of the links in your documentation each morning.', alt: 'The next days with events, a task that starts and a routine, and an open event beside them' },
      { picture: 'note', page: 'docs/notes/', name: 'Notes', short: 'Meetings, and what follows from them', text: 'Take notes or record a meeting, with the agreement of everybody. An agent writes up what was decided and what there is to do, and you choose what becomes a task or a spec.', alt: 'A note of a meeting with its decisions and what there is to do' },
      { picture: 'whiteboard', page: 'docs/whiteboard/', name: 'Whiteboard', short: 'Draw it, and give it to an agent', text: 'Draw a design or a screen, with symbols for servers, databases and people that are ready. Then give the drawing to an agent, which writes a spec from it, builds it or looks for what is missing.', alt: 'A drawing on the whiteboard' },
      { picture: 'analytics', page: 'docs/oversight/#the-workspace', name: 'Analytics', short: 'What the agents cost', text: 'Money and tokens by day, by kind of work and by folder, with the most expensive tasks. Money is shown for the agents that report it.', alt: 'The cost of the last 30 days as a chart and a table' },
    ],
    more: 'The console also has chats with an agent, a file editor and a terminal. Drop a screenshot on a task, and its agent gets it. A task can begin with an issue on GitHub or in Linear, which closes when the work lands. One search finds tasks, specs, notes, events and pages of the guide.',
    read: 'Read more in the guide', enlarge: 'Enlarge the picture',
  },
  planned: {
    title: 'Planned',
    text: 'These parts are designed and not built yet.',
    rows: [
      { spec: 'shared/comments-on-artifacts', name: 'Comments on everything', text: 'Point at a place in a spec, a change or a page and say what is wrong. The agent makes the next version from what the team wrote.' },
    ],
  },
  facts: {
    title: 'Your code, your computer, your costs',
    rows: [
      { name: 'Your code', text: 'Each task works in a git worktree, a second copy of the project with its own branch. Your own files stay as they are until you accept a result.' },
      { name: 'Your computer', text: 'Wallfacer is a single program on your computer. It keeps tasks and history in a folder of your home directory. You need no Wallfacer account.' },
      { name: 'Your models', text: 'Use the accounts you have: Claude, OpenAI, Cursor, another provider, or models on your own computer. You choose a model for everything, or another one for a single task. Agents run with the rights of your user account.' },
      { name: 'Your costs', text: 'Every task shows what it has cost, if its agent reports it. You can limit the time of a run, and the dollars or input tokens of a task.' },
      { name: 'Your history', text: 'Every step of every agent is kept, so you can look up later what an agent did, how long it took and what it cost.' },
      { name: 'Your calendar', text: 'Events from your Mac, from Google or from an address stand beside your work. Before a meeting, an agent can write a page on what was agreed and what has been done since.' },
      { name: 'Your recordings', text: 'Nothing is recorded before you press Record. The text is written by a program on your computer or by a service that you choose, and then the sound is deleted.' },
      { name: 'Your team', text: 'Run a server of your own, where people sign in with Google, GitHub or the sign-in of their company. They see the work that you choose to show and write to you about it. The code stays with you.' },
      { name: 'Before 1.0', text: 'Commands, settings and stored files can still change from one release to the next. The changelog lists these changes.' },
    ],
  },
  install: {
    title: 'Install',
    command: { title: 'macOS and Linux', text: 'The script puts the newest release into /usr/local/bin, or into ~/.local/bin if it has no permission to write there. It tells you if that folder is not on your PATH.' },
    files: { title: 'Or download the file', text: 'The file is the whole program. Rename it to wallfacer (on Windows wallfacer.exe) and move it to a folder on your PATH. On Linux, make it executable with chmod +x.', all: 'All releases and checksums' },
    needs: { title: 'Before you install', list: ['One account for the models, such as a Claude subscription or an OpenAI API key, and the program of its provider. The settings say how to install it', 'Git'] },
    first: {
      title: 'Start it',
      steps: [
        { command: 'wallfacer run', text: 'opens the console in your browser, where you choose the folder to work in' },
        { command: 'wallfacer doctor', text: 'checks the setup if something does not work' },
      ],
      next: 'Your first task, step by step',
    },
  },
  footer: { by: 'Made by', author: 'Changkun Ou', guide: 'Guide', reference: 'Technical reference', changelog: 'Changelog', releases: 'Releases', license: 'MIT License' },
};

export const zh: Text = {
  lang: 'zh-Hans',
  path: 'zh/',
  other: { path: '', name: 'English', label: '阅读英文版', start: '英文首页' },
  title: 'Wallfacer：自主软件工程平台',
  description: '放心时，它自主完成；不放心时，你全程掌控。从想法到设计文档，再到任务、代码和发布，都由 agent 推进，哪些步骤自动进行由你决定。',
  nav: { guide: '指南', changelog: '更新日志', github: 'GitHub 上的 Wallfacer', theme: '切换浅色与深色', skip: '跳到正文' },
  english: '（英文）',
  copy: { label: '复制', done: '已复制', failed: '已选中，请手动复制' },
  hero: {
    title: ['放心时，它自主完成。', '不放心时，你全程掌控。'],
    text: 'Wallfacer 是一个自主软件工程平台。agent 和你一起设计，然后编写、检查并交付代码。哪些步骤自动进行由你决定，每一步也都可以随时查看。它是开源软件，在你自己的电脑上运行。',
    guide: '阅读指南',
    runs: '支持你已经在用的：',
  },
  way: {
    title: '从想法到发布的每一步',
    text: 'agent 写代码的速度，已经超过了人阅读的速度。所以 Wallfacer 也负责代码前后的工程环节：动手前有设计，每个任务有检查标准，交付前有评审，每一步都有记录。',
    steps: [
      { name: '想法', text: '和读得懂你代码的 agent 一起讨论，也可以从会议记录开始。' },
      { name: '设计文档', text: '写清楚要做什么，作为文件保存在仓库里。' },
      { name: '任务', text: '拆分成任务，写明先后依赖和检查方法。' },
      { name: '代码', text: '多个 agent 同时工作，各用一份独立的项目副本。' },
      { name: '监督', text: '其他 agent 测试并评审改动。你查看结论，可以评论任何一行。' },
      { name: '交付', text: '验收后的改动按你项目的方式交付：直接推送，或通过 pull request。' },
      { name: '上线', text: '用标签发布版本，或者每次交付后由你现有的部署流程接手。用户遇到的错误，可以成为下一个任务。' },
    ],
  },
  film: {
    title: '一个任务，从创建到合并',
    note: '画面录自真实的控制台，示例项目是一个记录工时的小工具。片中的 agent 按脚本演示，等待的时间已经剪掉。',
    play: '播放', pause: '暂停', label: '创建一个任务，agent 开始工作，评论其中一行改动，最后合并。',
    parts: [
      { title: '创建任务', text: '说明要改什么，以及怎样检查。' },
      { title: 'agent 开始工作', text: '它在自己的分支上，使用独立的项目副本。多个任务可以同时运行，数量由你设定（最初是一个）。' },
      { title: '查看结果', text: '评论某一行改动，agent 会接着修改。' },
      { title: '验收并合并', text: 'Wallfacer 提交这些改动，并合并到你的分支。' },
    ],
  },
  autonomy: {
    title: '自动化到什么程度，由你决定',
    text: '七个开关各对应一个步骤，打开后由 Wallfacer 自动完成。最初全部关闭，需要哪个就打开哪个。可以在这里试一试，其中两个已经打开：',
    switches: [
      { id: 'implement', name: 'Implement', text: '运行中的任务未达到上限时，自动开始待办任务' },
      { id: 'test', name: 'Test', text: '由另一个 agent 测试每个结果' },
      { id: 'review', name: 'Review', text: '一个 agent 为改动辩护，其他 agent 挑错。代替 Test，暂不支持 Windows' },
      { id: 'submit', name: 'Submit', text: '自动验收已完成的任务，不再询问你。打开 Test 或 Review 后，只验收通过的任务' },
      { id: 'catchup', name: 'Catch up', text: '你的分支有新提交时，对等待中的任务执行 rebase。仓库需要有远程地址' },
      { id: 'repair', name: 'Repair', text: '把 GitHub 上未通过的检查和 pull request 的冲突交给 agent 修复' },
      { id: 'revise', name: 'Revise', text: '把 GitHub 上评审提出的要求交给 agent 处理' },
    ],
    steps: [
      { id: 'start', name: '开始任务' }, { id: 'write', name: '修改代码' }, { id: 'sync', name: '与你的分支同步' },
      { id: 'check', name: '检查结果' }, { id: 'accept', name: '验收' }, { id: 'repair', name: '修复未通过的检查' }, { id: 'revise', name: '处理评审意见' },
    ],
    by: { you: '你', wallfacer: 'Wallfacer', agent: 'agent', nobody: '无人检查' },
    left: '留给你的工作：', leftAtLast: '创建任务，处理失败的任务', between: '、',
  },
  screens: {
    title: '控制台里有什么',
    list: [
      { picture: 'board', page: 'docs/board/', name: 'Board 看板', short: '每个任务都在对应状态的列中', text: '四列分别是计划中、运行中、等你处理和已完成的任务。卡片上标明由哪个 agent 执行、花费多少、在等什么。', alt: '看板的四列：Backlog、In progress、Waiting 和 Done' },
      { picture: 'task-changes', page: 'docs/oversight/', name: 'Changes 改动', short: '可以评论任意一行改动', text: '一个任务改动的所有代码行。点击其中一行，就可以把意见写给 agent。', alt: '一个任务改动的文件，逐行显示' },
      { picture: 'task-preview', page: 'docs/preview/', name: 'Preview 预览', short: '验收之前先试用', text: '从任务的项目副本启动你的应用，在任务旁边直接查看页面。可以同时运行多个，各用各的端口。出错时，点一下就能把输出发给 agent。', alt: '一个打开的任务，显示着它的应用页面' },
      { picture: 'shipping', page: 'docs/shipping/', name: 'Shipping 交付', short: '哪些改动正在送到用户手中', text: '从验收到发布：排队合并、拉取请求及其检查和评审、已进入分支、已部署。每一行都写明工作卡在哪里，并提供对应的按钮。', alt: '正在进入 main 的工作、尚未发布的改动和最近的版本' },
      { picture: 'production', page: 'docs/shipping/#in-production', name: 'In production 线上错误', short: '发布之后出了什么问题', text: '连接应用的地址、Sentry 或你自己的命令。每个错误都写明随哪个版本出现、可能由哪个任务引起，需要修复时可以变成新的任务。', alt: '线上应用的错误，以及各自对应的版本和任务' },
      { picture: 'plan', page: 'docs/plan/', name: 'Plan 规划', short: '设计文档，拆分后成为任务', text: '设计文档（spec）是仓库里的 Markdown 文件。可以和 agent 一起写、拆分，拆出的各部分会成为看板上的任务。', alt: '一份打开的设计文档，旁边是全部文档的列表' },
      { picture: 'plan-map', page: 'docs/plan-map/', name: 'Map 总览图', short: '一张图看清依赖关系', text: '所有设计文档和任务画在一张图里，箭头表示哪项工作要等哪项工作完成。', alt: '设计文档和任务的关系图，最长的一条链已标出' },
      { picture: 'agents', page: 'docs/agent-graph/', name: 'Agents', short: '多个 agent 分工合作，互相检查', text: '说明一个 agent 应该擅长什么，就能得到它的初稿。在图上把 agent 连成工作流：谁先做，谁同时做，谁检查并把工作送回，直到合格。可以马上试运行，并看到每个 agent 的进展。', alt: '一个工作流的图，其中测试者会把工作送回，下方是最近的运行' },
      { picture: 'schedule', page: 'docs/schedule/', name: 'Schedule 日程', short: '你的日程，以及定时开始的任务', text: '把接下来的事放在一张列表里：带提醒的日程、稍后开始的任务，以及重复执行的任务，例如每天早上检查一次文档里的链接。', alt: '接下来几天的日程、一个定时开始的任务和一个重复执行的任务，旁边是打开的一条日程' },
      { picture: 'note', page: 'docs/notes/', name: 'Notes 笔记', short: '会议内容，以及接下来要做的事', text: '可以自己记录，也可以在所有人同意后录音。agent 整理出决定和待办事项，由你选择哪些成为任务或设计文档。', alt: '一份会议笔记，列出决定和待办事项' },
      { picture: 'whiteboard', page: 'docs/whiteboard/', name: 'Whiteboard 白板', short: '画出来，再交给 agent', text: '画一个设计或一个界面，服务器、数据库、用户等图形可以直接使用。画好后交给 agent，由它写成设计文档、动手实现，或者找出遗漏的地方。', alt: '白板上的一张图' },
      { picture: 'analytics', page: 'docs/oversight/#the-workspace', name: 'Analytics 统计', short: 'agent 花了多少钱', text: '按日期、工作类型和文件夹统计花费与 token，并列出花费最高的任务。只有会报告花费的 agent 才显示金额。', alt: '最近 30 天的花费，用图和表格显示' },
    ],
    more: '控制台里还有与 agent 的对话、文件编辑器和终端，也可以把截图拖进任务，交给 agent。任务可以从 GitHub 或 Linear 的 issue 开始，合入后 issue 自动关闭。一个搜索框就能找到任务、设计文档、笔记、日程和指南。控制台和指南目前只有英文。',
    read: '在指南中阅读', enlarge: '放大图片',
  },
  planned: {
    title: '计划中',
    text: '以下功能已有设计，尚未实现。',
    rows: [
      { spec: 'shared/comments-on-artifacts', name: '处处可以评论', text: '在设计文档、代码改动或页面上指出问题，agent 根据团队的意见做出下一版。' },
    ],
  },
  facts: {
    title: '你的代码、电脑和花费',
    rows: [
      { name: '代码', text: '每个任务都在独立的 git worktree 中进行，也就是项目的另一份副本，有自己的分支。验收结果之前，你自己的文件不会变。' },
      { name: '电脑', text: 'Wallfacer 是在你电脑上运行的单个程序，任务和历史保存在用户目录下的一个文件夹里，不需要注册 Wallfacer 账号。' },
      { name: '模型', text: '使用你已有的账号：Claude、OpenAI、Cursor、其他服务商，或者你电脑上的模型。可以为所有任务选一个模型，也可以为单个任务另选。agent 以你的用户权限运行。' },
      { name: '花费', text: '每个任务都显示已经花了多少钱，前提是所用的 agent 会报告花费。可以限制每次运行的时间，以及每个任务的金额或输入 token。' },
      { name: '历史', text: '每个 agent 的每一步都会保留，以后可以查到它做了什么、用了多少时间和花费。' },
      { name: '日历', text: 'Mac 日历、Google 日历或日历地址里的日程，和你的工作显示在一起。开会前，agent 可以整理出之前的约定和已经完成的部分。' },
      { name: '录音', text: '只有你按下 Record 才会录音。文字由你电脑上的程序或你选择的服务生成，之后录音会被删除。' },
      { name: '团队', text: '可以运行自己的服务器，成员用 Google、GitHub 或公司的登录方式登录，查看你愿意展示的工作，并就任务给你留言。代码始终留在你的电脑上。' },
      { name: '版本', text: 'Wallfacer 还没有到 1.0。命令、设置和保存的文件在版本之间可能变化，更新日志会列出这些变化。' },
    ],
  },
  install: {
    title: '安装',
    command: { title: 'macOS 和 Linux', text: '脚本把最新版本放到 /usr/local/bin；没有写入权限时，放到 ~/.local/bin。如果这个文件夹不在 PATH 中，脚本会提示。' },
    files: { title: '或者下载文件', text: '下载的单个文件就是完整程序。把它改名为 wallfacer（Windows 上是 wallfacer.exe），放到 PATH 中的一个文件夹里。在 Linux 上请先用 chmod +x 加上执行权限。', all: '全部版本与校验和' },
    needs: { title: '安装前需要', list: ['一个模型账号，例如 Claude 订阅或 OpenAI API 密钥，以及该服务商的程序。设置页会说明如何安装', 'Git'] },
    first: {
      title: '安装之后',
      steps: [
        { command: 'wallfacer run', text: '在浏览器中打开控制台，选择 agent 要处理的项目文件夹' },
        { command: 'wallfacer doctor', text: '遇到问题时，检查安装和设置' },
      ],
      next: '一步步完成第一个任务',
    },
  },
  footer: { by: '作者', author: '欧长坤', guide: '指南', reference: '技术文档', changelog: '更新日志', releases: '发布版本', license: 'MIT 许可证' },
};
