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
  /** The way of a large piece of work. */
  way: { title: string; text: string; steps: { name: string; text: string }[] };
  film: { title: string; note: string; play: string; pause: string; label: string; parts: { title: string; text: string }[] };
  autonomy: {
    title: string;
    text: string;
    switches: { id: SwitchId; name: string; text: string }[];
    steps: { id: StepId; name: string }[];
    by: Record<Doer, string>;
  };
  screens: { title: string; list: { picture: string; page: string; name: string; short: string; text: string; alt: string }[]; more: string; read: string; enlarge: string };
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
  description: 'Wallfacer runs coding agents on your computer. You write tasks, agents work on them, and you review and merge the changes. You choose which steps run automatically.',
  nav: { guide: 'Guide', changelog: 'Changelog', github: 'Wallfacer on GitHub', theme: 'Light or dark', skip: 'Go to the content' },
  english: '',
  copy: { label: 'Copy', done: 'Copied', failed: 'Selected, copy it now' },
  hero: {
    title: ['Full autonomy when you trust it.', 'Full control when you don’t.'],
    text: 'Wallfacer runs coding agents on your computer. You write tasks, agents work on them, and you review and merge the changes. Starting, testing and merging can also run automatically. Wallfacer is open source.',
    guide: 'Read the guide',
    runs: 'Works with',
  },
  film: {
    title: 'One task, from description to merge',
    note: 'Recorded in the console with a small example project. The agent follows a script, and waiting times are cut.',
    play: 'Play the film', pause: 'Pause the film', label: 'A task is created, an agent works on it, a comment is written on its changes, and they are merged.',
    parts: [
      { title: 'Create a task', text: 'Say what should change and how to check it.' },
      { title: 'An agent works on it', text: 'It has its own copy of the project, on its own branch. Your files do not change.' },
      { title: 'Review the changes', text: 'Comment on a line, and the agent goes on from there.' },
      { title: 'Accept them', text: 'Wallfacer commits the work and merges it into your branch.' },
    ],
  },
  way: {
    title: 'From an idea to a release',
    text: 'A small change starts as a task. A larger one starts with a chat or a spec.',
    steps: [
      { name: 'Idea', text: 'Discuss it with an agent that reads your code, or start from the notes of a meeting.' },
      { name: 'Spec', text: 'Write down what to build, as a Markdown file in your repository.' },
      { name: 'Tasks', text: 'Split the spec into tasks. A task can wait for others, and says how its result is checked.' },
      { name: 'Code', text: 'Several agents can work at the same time. You set how many.' },
      { name: 'Review', text: 'Other agents can test and review a result before you look at it.' },
      { name: 'Release', text: 'Work is merged on your computer, pushed, or sent as a pull request. You release it with a version tag, or your project is deployed from its branch.' },
    ],
  },
  autonomy: {
    title: 'Choose what runs automatically',
    text: 'Each switch hands one step to Wallfacer. In a new workspace all of them are off. Try them here:',
    switches: [
      { id: 'implement', name: 'Implement', text: 'Starts tasks from the backlog when there is room' },
      { id: 'test', name: 'Test', text: 'Lets an agent test each result' },
      { id: 'review', name: 'Review', text: 'One agent defends the change, others look for faults. Takes the place of Test; not on Windows yet' },
      { id: 'catchup', name: 'Catch up', text: 'Rebases waiting tasks when your branch has new commits' },
      { id: 'submit', name: 'Submit', text: 'Accepts finished tasks. With Test or Review on, only those that passed' },
      { id: 'repair', name: 'Repair', text: 'Sends an agent the checks that failed on GitHub, and conflicts of a pull request' },
      { id: 'revise', name: 'Revise', text: 'Sends an agent what the reviews on GitHub ask for' },
    ],
    steps: [
      { id: 'write', name: 'Write the tasks' }, { id: 'start', name: 'Start the tasks' }, { id: 'check', name: 'Check the results' }, { id: 'sync', name: 'Rebase waiting tasks' },
      { id: 'accept', name: 'Accept the results' }, { id: 'repair', name: 'Send failed checks to the agent' }, { id: 'revise', name: 'Send reviews to the agent' }, { id: 'failed', name: 'Look at tasks that failed' },
    ],
    by: { you: 'Done by you', wallfacer: 'Done by Wallfacer', nobody: 'Done by nobody' },
  },
  screens: {
    title: 'The console',
    list: [
      { picture: 'board', page: 'docs/board/', name: 'Board', short: 'All tasks, in columns by their state', text: 'A card shows what its task waits for and what it has cost. A task can start from an issue on GitHub or in Linear, which closes when the work is merged.', alt: 'The board with its four columns: Backlog, In progress, Waiting and Done' },
      { picture: 'task-changes', page: 'docs/oversight/', name: 'Changes', short: 'Read a change and comment on its lines', text: 'The agent answers each comment where you wrote it. The other tabs of the task show every step of the agent and a summary of its work.', alt: 'The changed files of a task, line by line' },
      { picture: 'task-preview', page: 'docs/preview/', name: 'Preview', short: 'Try the change before you accept it', text: 'Your app runs from the copy that the task works in, and its page is shown in the task. Several previews can run at once, each on its own port.', alt: 'An open task with the page of its app' },
      { picture: 'shipping', page: 'docs/shipping/', name: 'Shipping', short: 'What is not released yet', text: 'The commits since the last release, and pull requests with their checks and reviews. When you connect a source such as Sentry, errors in production are listed too, and can become tasks.', alt: 'The Shipping page with the work that is not released' },
      { picture: 'plan', page: 'docs/plan/', name: 'Plan', short: 'Write specs and turn them into tasks', text: 'A spec says why something is built and how. An agent can write it with you and split it into tasks. A map shows which specs and tasks depend on each other.', alt: 'An open spec beside the list of all specs' },
      { picture: 'agents', page: 'docs/agent-graph/', name: 'Agents', short: 'Combine agents into workflows', text: 'A workflow says which agents work on a task, in which order, and who checks whom. An agent that checks can send the work back.', alt: 'The Agents page' },
      { picture: 'schedule', page: 'docs/schedule/', name: 'Schedule', short: 'Events, and work that starts at a time', text: 'Your own events and those of connected calendars, tasks that start at a date, and routines, which are tasks that start again and again.', alt: 'The Schedule page with the agenda and an open event' },
      { picture: 'note', page: 'docs/notes/', name: 'Notes', short: 'Write down or record a meeting', text: 'An agent writes up what was said and proposes tasks and specs. You decide which of them are made.', alt: 'An open note with what there is to do' },
      { picture: 'whiteboard', page: 'docs/whiteboard/', name: 'Whiteboard', short: 'Draw something and give it to an agent', text: 'The agent gets the drawing with your message. It can write a spec for what is in it, or propose tasks.', alt: 'A drawing on the whiteboard' },
      { picture: 'analytics', page: 'docs/oversight/#the-workspace', name: 'Analytics', short: 'What the work costs', text: 'Cost and tokens by day, kind of work, status and folder, and how long tasks take.', alt: 'The costs of the last weeks' },
    ],
    more: 'There is also a chat with an agent, a file editor, a terminal, and a search over tasks, specs, notes, events and the guide.',
    read: 'More in the guide', enlarge: 'Enlarge the picture',
  },
  facts: {
    title: 'Data, models and costs',
    rows: [
      { name: 'Data', text: 'Wallfacer is a single program. Tasks, history and settings are kept on your computer, in <code>~/.wallfacer</code>. You need no Wallfacer account.' },
      { name: 'Models', text: 'Use an account that you have, with Claude, OpenAI, Cursor or another provider, or models on your own computer. You choose one model for everything, or another for a single task.' },
      { name: 'Permissions', text: 'Agents run with all the permissions of your user account. Run Wallfacer only on machines you trust.' },
      { name: 'Costs', text: 'A task shows what it has cost, if its agent reports it. You can give a task a budget of time or dollars. The agent plans with it, but nothing stops when it is used up.' },
      { name: 'Teams', text: 'A team can share a board on a server that one of its members runs. The agents of each member run on their own computer, with their own accounts.' },
      { name: 'Before 1.0', text: 'Commands, settings and stored files can still change from one release to the next. The changelog lists these changes.' },
    ],
  },
  install: {
    title: 'Install',
    command: { title: 'macOS and Linux', text: 'The script puts the newest release into <code>/usr/local/bin</code>, or into <code>~/.local/bin</code> if it may not write there.' },
    files: { title: 'Or download the file', text: 'Rename it to <code>wallfacer</code> (on Windows <code>wallfacer.exe</code>) and move it to a folder on your <code>PATH</code>. On Linux, make it executable with <code>chmod +x</code>.', all: 'All releases' },
    needs: { title: 'What you need', list: ['An account for the models, such as a Claude subscription or an OpenAI API key, and the program of its provider', 'Git'] },
    first: {
      title: 'Start',
      steps: [
        { command: 'wallfacer run', text: 'opens the console in your browser' },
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
  description: 'Wallfacer 在你的电脑上运行编程 agent。你编写任务，agent 完成，你评审并合并改动。哪些步骤自动进行由你决定。',
  nav: { guide: '指南', changelog: '更新日志', github: 'GitHub 上的 Wallfacer', theme: '切换浅色与深色', skip: '跳到正文' },
  english: '（英文）',
  copy: { label: '复制', done: '已复制', failed: '已选中，请手动复制' },
  hero: {
    title: ['放心时，它自主完成。', '不放心时，你全程掌控。'],
    text: 'Wallfacer 在你的电脑上运行编程 agent。你编写任务，agent 完成，你评审并合并改动。开始、测试和合并也可以自动进行。Wallfacer 是开源软件。',
    guide: '阅读指南',
    runs: '支持',
  },
  film: {
    title: '一个任务，从创建到合并',
    note: '画面录自控制台，使用一个小型示例项目。片中的 agent 按脚本演示，等待的时间已经剪掉。',
    play: '播放', pause: '暂停', label: '创建一个任务，agent 开始工作，评论其中一行改动，最后合并。',
    parts: [
      { title: '创建任务', text: '说明要改什么，以及怎样检查。' },
      { title: 'agent 开始工作', text: '它使用独立的项目副本，在自己的分支上工作。你的文件不会变。' },
      { title: '评审改动', text: '评论某一行，agent 会接着修改。' },
      { title: '验收', text: 'Wallfacer 提交这些改动，并合并到你的分支。' },
    ],
  },
  way: {
    title: '从想法到发布',
    text: '小的改动直接写成任务。大的改动从对话或设计文档开始。',
    steps: [
      { name: '想法', text: '和读得懂你代码的 agent 讨论，或者从会议笔记开始。' },
      { name: '设计文档', text: '写清楚要做什么，作为 Markdown 文件保存在仓库里。' },
      { name: '任务', text: '把设计文档拆分成任务。任务可以等待其他任务，并写明怎样检查结果。' },
      { name: '代码', text: '多个 agent 可以同时工作，数量由你设定。' },
      { name: '评审', text: '你查看结果之前，可以先由其他 agent 测试和评审。' },
      { name: '发布', text: '改动在你的电脑上合并、推送，或者作为 pull request 提交。用版本标签发布，或者由你的项目从分支自动部署。' },
    ],
  },
  autonomy: {
    title: '选择哪些步骤自动进行',
    text: '每个开关把一个步骤交给 Wallfacer。新的工作区里全部关闭。可以在这里试一试：',
    switches: [
      { id: 'implement', name: 'Implement', text: '有空位时，自动开始待办任务' },
      { id: 'test', name: 'Test', text: '由 agent 测试每个结果' },
      { id: 'review', name: 'Review', text: '一个 agent 为改动辩护，其他 agent 挑错。代替 Test，暂不支持 Windows' },
      { id: 'catchup', name: 'Catch up', text: '你的分支有新提交时，对等待中的任务执行 rebase' },
      { id: 'submit', name: 'Submit', text: '自动验收已完成的任务。打开 Test 或 Review 后，只验收通过的任务' },
      { id: 'repair', name: 'Repair', text: '把 GitHub 上未通过的检查和 pull request 的冲突交给 agent' },
      { id: 'revise', name: 'Revise', text: '把 GitHub 上评审提出的要求交给 agent' },
    ],
    steps: [
      { id: 'write', name: '编写任务' }, { id: 'start', name: '开始任务' }, { id: 'check', name: '检查结果' }, { id: 'sync', name: '对等待中的任务执行 rebase' },
      { id: 'accept', name: '验收结果' }, { id: 'repair', name: '把未通过的检查交给 agent' }, { id: 'revise', name: '把评审意见交给 agent' }, { id: 'failed', name: '查看失败的任务' },
    ],
    by: { you: '由你完成', wallfacer: '由 Wallfacer 完成', nobody: '没有人做' },
  },
  screens: {
    title: '控制台',
    list: [
      { picture: 'board', page: 'docs/board/', name: 'Board 看板', short: '全部任务，按状态分列', text: '卡片上标明任务在等什么、已经花费多少。任务可以从 GitHub 或 Linear 的 issue 开始，改动合并后 issue 会关闭。', alt: '看板的四列：Backlog、In progress、Waiting 和 Done' },
      { picture: 'task-changes', page: 'docs/oversight/', name: 'Changes 改动', short: '阅读改动，评论其中的代码行', text: 'agent 会在你评论的位置逐条回答。任务的其他标签页里有 agent 的每一步和工作摘要。', alt: '一个任务改动的文件，逐行显示' },
      { picture: 'task-preview', page: 'docs/preview/', name: 'Preview 预览', short: '验收之前先试用', text: '你的应用从任务的项目副本启动，页面直接显示在任务里。可以同时运行多个预览，各用各的端口。', alt: '一个打开的任务，显示着它的应用页面' },
      { picture: 'shipping', page: 'docs/shipping/', name: 'Shipping 交付', short: '哪些改动还没有发布', text: '列出上次发布之后的提交，以及 pull request 的检查和评审。连接 Sentry 等来源后，也会列出线上错误，可以把它们变成任务。', alt: 'Shipping 页面，列出尚未发布的工作' },
      { picture: 'plan', page: 'docs/plan/', name: 'Plan 规划', short: '编写设计文档，拆分成任务', text: '设计文档（spec）写明为什么做、怎样做。agent 可以和你一起写，并把它拆分成任务。总览图显示设计文档和任务之间的依赖。', alt: '一份打开的设计文档，旁边是全部文档的列表' },
      { picture: 'agents', page: 'docs/agent-graph/', name: 'Agents', short: '把 agent 组合成工作流', text: '工作流规定哪些 agent 处理任务、按什么顺序、由谁检查谁。负责检查的 agent 可以把工作退回。', alt: 'Agents 页面' },
      { picture: 'schedule', page: 'docs/schedule/', name: 'Schedule 日程', short: '日程，以及定时开始的工作', text: '包括你自己的日程、已连接日历里的日程、到指定日期开始的任务，以及反复执行的任务。', alt: 'Schedule 页面，显示近期安排和一条打开的日程' },
      { picture: 'note', page: 'docs/notes/', name: 'Notes 笔记', short: '记录会议，或者录音', text: 'agent 整理会议内容，并提出任务和设计文档的建议。采用哪些由你决定。', alt: '一份打开的笔记，列出待办事项' },
      { picture: 'whiteboard', page: 'docs/whiteboard/', name: 'Whiteboard 白板', short: '画出来，再交给 agent', text: 'agent 会随你的消息收到这张图，可以据此写设计文档，或者提出任务。', alt: '白板上的一张图' },
      { picture: 'analytics', page: 'docs/oversight/#the-workspace', name: 'Analytics 统计', short: '工作花费了多少', text: '按日期、工作类型、状态和文件夹统计花费与 token，并显示任务用了多长时间。', alt: '最近几周的花费' },
    ],
    more: '控制台里还有与 agent 的对话、文件编辑器、终端，以及对任务、设计文档、笔记、日程和指南的搜索。控制台和指南目前只有英文。',
    read: '在指南中阅读', enlarge: '放大图片',
  },
  facts: {
    title: '数据、模型和花费',
    rows: [
      { name: '数据', text: 'Wallfacer 是单个程序。任务、历史和设置保存在你电脑上的 <code>~/.wallfacer</code> 中，不需要注册 Wallfacer 账号。' },
      { name: '模型', text: '使用你已有的账号：Claude、OpenAI、Cursor、其他服务商，或者你电脑上的模型。可以为所有任务选一个模型，也可以为单个任务另选。' },
      { name: '权限', text: 'agent 以你的用户账号的全部权限运行。请只在你信任的电脑上运行 Wallfacer。' },
      { name: '花费', text: '任务会显示已经花了多少钱，前提是所用的 agent 会报告花费。可以给任务设定时间或金额的预算。agent 会按预算安排工作，但预算用完时不会自动停止。' },
      { name: '团队', text: '团队可以共用一个看板，它放在由某个成员运行的服务器上。每个成员的 agent 在自己的电脑上运行，使用自己的账号。' },
      { name: '1.0 之前', text: '命令、设置和保存的文件在版本之间可能变化，更新日志会列出这些变化。' },
    ],
  },
  install: {
    title: '安装',
    command: { title: 'macOS 和 Linux', text: '脚本把最新版本放到 <code>/usr/local/bin</code>；没有写入权限时，放到 <code>~/.local/bin</code>。' },
    files: { title: '或者下载文件', text: '把文件改名为 <code>wallfacer</code>（Windows 上是 <code>wallfacer.exe</code>），放到 <code>PATH</code> 中的一个文件夹里。在 Linux 上用 <code>chmod +x</code> 加上执行权限。', all: '全部版本' },
    needs: { title: '需要准备', list: ['一个模型账号，例如 Claude 订阅或 OpenAI API 密钥，以及该服务商的程序', 'Git'] },
    first: {
      title: '开始使用',
      steps: [
        { command: 'wallfacer run', text: '在浏览器中打开控制台' },
        { command: 'wallfacer doctor', text: '遇到问题时，检查安装和设置' },
      ],
      next: '一步步完成第一个任务',
    },
  },
  footer: { by: '作者', author: '欧长坤', guide: '指南', reference: '技术文档', changelog: '更新日志', releases: '发布版本', license: 'MIT 许可证' },
};
