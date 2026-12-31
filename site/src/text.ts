// The words of the start page and of the frame around every page, in both
// languages. Names of buttons and switches stay as the console shows them.
import type { Doer, StepId, SwitchId } from './steps.ts';

/** A film that the console plays by itself, see frontend/demo/film/. One with parts is a longer story. The others show a function each, and `page` is where the guide describes it. */
export type Film = { film: string } & ({ parts: { title: string; text: string }[] } | { name: string; page: string; text: string });
/** What somebody wants to do, with the films that show it. The short name is for a phone. */
export interface Case { icon: 'merge' | 'board' | 'review' | 'plan' | 'routines'; name: string; short: string; films: Film[] }

export interface Text {
  lang: 'en' | 'zh-Hans';
  /** Where the start page is, and where the one in the other language is. */
  path: string;
  other: { path: string; name: string; label: string; start: string };
  title: string;
  description: string;
  nav: { guide: string; changelog: string; github: string; theme: string; skip: string };
  copy: { label: string; done: string; failed: string };
  /** Stands behind a link to the technical reference, which is only in English. */
  english: string;
  /** Around the text of a document. */
  doc: {
    overview: string; pages: string; allPages: string; contents: string; nextPages: string; previous: string; next: string; source: string;
    about: { guide: string; reference: string; changelog: string };
    versions: string; download: (version: string) => string;
    diagram: string; picture: (name: string) => string;
  };
  /** The title is two sentences, each on lines of its own. */
  hero: { title: [string, string]; text: string; guide: string; runs: string };
  /** The way of a large piece of work. */
  way: { title: string; text: string; steps: { name: string; text: string }[] };
  /** The window with the console. `text` says what to do in a story, and `onPhone` where that is another thing there. */
  demo: { label: string; cases: Case[]; read: string; play: string; pause: string; large: string; back: string; use: string };
  autonomy: {
    title: string;
    text: string;
    switches: { id: SwitchId; name: string; text?: string }[];
    steps: { id: StepId; name: string }[];
    by: Record<Doer, string>;
  };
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
  doc: {
    overview: 'Overview', pages: 'Pages', allPages: 'All pages', contents: 'On this page', nextPages: 'Next pages', previous: 'Previous', next: 'Next', source: 'This page on GitHub',
    about: { guide: 'How to use Wallfacer: the pages of the guide in the order to read them.', reference: 'How Wallfacer is built, for people who change it.', changelog: 'What changed in each version of Wallfacer.' },
    versions: 'Versions', download: (version) => `Download ${version}`,
    diagram: 'Enlarge the diagram', picture: (name) => `Enlarge the picture: ${name}`,
  },
  copy: { label: 'Copy', done: 'Copied', failed: 'Selected, copy it now' },
  hero: {
    title: ['Full autonomy when you trust it.', 'Full control when you don’t.'],
    text: 'Wallfacer runs coding agents on your computer. You write tasks, agents work on them, and you review and merge the changes. Starting, reviewing and merging can also run automatically. Wallfacer is open source.',
    guide: 'Read the guide',
    runs: 'Works with',
  },
  demo: {
    label: 'The console at work',
    cases: [
      { icon: 'merge', name: 'Request to release', short: 'Release', films: [
        { film: 'ship', parts: [
          { title: 'Say what you want', text: 'An agent reads the code and proposes a task.' },
          { title: 'An agent works on it', text: 'It has its own copy of the project. Your files do not change.' },
          { title: 'Review the changes', text: 'Comment on a line, and the agent goes on from there.' },
          { title: 'Merge', text: 'The work is committed and merged into your branch.' },
          { title: 'Release', text: 'Choose the version. Its notes are written from the changes.' },
        ] },
      ] },
      { icon: 'board', name: 'Manage tasks', short: 'Tasks', films: [
        { film: 'inbox', page: 'docs/inbox/', name: 'Inbox', text: 'Everything that waits for you, from all projects. An agent goes on as soon as you answer its question.' },
        { film: 'board', page: 'docs/board/', name: 'Board', text: 'Write a task and start it. The same tasks can be shown as a list.' },
        { film: 'models', page: 'docs/configuration/#models', name: 'Models', text: '<b>Auto</b> uses your default model. A chat or a task can have another one.' },
        { film: 'agents', page: 'docs/agent-graph/', name: 'Agents', text: 'Choose which agents work on a task, in which order, and who checks whom.' },
        { film: 'automation', page: 'docs/automation/', name: 'Automation', text: 'Tasks can start, be fixed, merged and released by themselves. You choose which of these.' },
      ] },
      { icon: 'review', name: 'Review and ship', short: 'Review', films: [
        { film: 'review', page: 'docs/workspaces/#review', name: 'Review', text: 'Other agents check the work before you merge it. You see each problem and what the agent answered, and can have all of them fixed.' },
        { film: 'preview', page: 'docs/preview/', name: 'Preview', text: 'Try your app with the change, without it, and as wide as a phone.' },
        { film: 'sync', page: 'docs/workspaces/#branches', name: 'Sync', text: 'Gets the new commits and sends yours. An agent resolves conflicts.' },
        { film: 'shipping', page: 'docs/shipping/', name: 'Shipping', text: 'Pull requests with their checks, and what is not released yet.' },
        { film: 'errors', page: 'docs/shipping/#in-production', name: 'Errors', text: 'An error in production becomes a task.' },
      ] },
      { icon: 'plan', name: 'Plan ahead', short: 'Plan', films: [
        { film: 'plan', page: 'docs/plan/', name: 'Plan', text: 'Write down what to build. The map shows what depends on what.' },
        { film: 'schedule', page: 'docs/schedule/', name: 'Schedule', text: 'Your events, and what agents do for them. Routines start again and again.' },
        { film: 'notes', page: 'docs/notes/', name: 'Notes', text: 'Record a meeting. An agent writes the summary and proposes tasks.' },
        { film: 'whiteboard', page: 'docs/whiteboard/', name: 'Whiteboard', text: 'Draw it. An agent makes tasks or a spec from the drawing.' },
      ] },
      { icon: 'routines', name: 'Day to day', short: 'Daily', films: [
        { film: 'files', page: 'docs/files/', name: 'Files', text: 'Read and edit your code. Send a comment on a line to an agent.' },
        { film: 'search', page: 'docs/configuration/#in-the-search', name: 'Search', text: 'Tasks, chats, specs, files, notes, events and the guide, in one place.' },
        { film: 'terminal', page: 'docs/workspaces/#the-terminal', name: 'Terminal', text: 'A shell in the folder of your project.' },
        { film: 'usage', page: 'docs/oversight/#the-workspace', name: 'Usage', text: 'What the work costs, by day, activity and status.' },
        { film: 'phone', page: 'docs/other-devices/#on-a-phone', name: 'Phone', text: 'Answer, review and merge from your phone.' },
      ] },
    ],
    read: 'More in the guide', play: 'Play', pause: 'Pause', large: 'Full window', back: 'Back', use: 'Use the console yourself',
  },
  way: {
    title: 'From an idea to a release',
    text: 'A small change starts as a task. A larger one starts with a chat or a spec.',
    steps: [
      { name: 'Idea', text: 'Discuss it with an agent that reads your code, or start from the notes of a meeting.' },
      { name: 'Spec', text: 'Write down what to build, as a Markdown file in your repository.' },
      { name: 'Tasks', text: 'Split the spec into tasks. A task can wait for others, and says how its result is checked.' },
      { name: 'Code', text: 'Several agents can work at the same time. You set how many.' },
      { name: 'Review', text: 'Your tests can run on a result, and other agents can review it, before it is merged.' },
      { name: 'Release', text: 'Work is merged on your computer, pushed, or sent as a pull request. You release it with a version tag, or your project is deployed from its branch.' },
    ],
  },
  autonomy: {
    title: 'Choose what runs automatically',
    text: 'Each switch hands one step to Wallfacer. In a new workspace all of them are off. Try them here:',
    switches: [
      { id: 'issues', name: 'Tasks from issues', text: 'Each issue with your label becomes a task, from GitHub or Linear' },
      { id: 'errors', name: 'Tasks from errors', text: 'Each new error in production becomes a task' },
      { id: 'implement', name: 'Start', text: 'Tasks of the backlog, as many as may run at the same time' },
      { id: 'repair', name: 'Fix', text: 'Failed checks on GitHub, and answer the reviews of the pull request' },
      { id: 'submit', name: 'Merge', text: 'Finished tasks, once your hooks and the review by agents have passed, if you use them' },
      { id: 'release', name: 'Release', text: 'With each merge, daily or weekly, once the checks have passed' },
    ],
    steps: [
      { id: 'create', name: 'Create the tasks' }, { id: 'start', name: 'Start the tasks' }, { id: 'check', name: 'Check the results' },
      { id: 'repair', name: 'Fix failed checks and answer reviews' }, { id: 'accept', name: 'Accept the results' }, { id: 'release', name: 'Release a version' }, { id: 'failed', name: 'Look at tasks that failed' },
    ],
    by: { you: 'Done by hand', wallfacer: 'Done autonomously', nobody: 'Not done' },
  },
  facts: {
    title: 'Data, models and costs',
    rows: [
      { name: 'Data', text: 'Wallfacer is a single program. Tasks, history and settings are kept on your computer, in <code>~/.latere</code>. You need no Wallfacer account.' },
      { name: 'Models', text: 'Use an account that you have, with Latere, Claude, OpenAI, Grok Build or another provider, or models on your own computer. You choose one model for everything, or another for a single task.' },
      { name: 'Permissions', text: 'Agents run with all the permissions of your user account. Run Wallfacer only on machines you trust.' },
      { name: 'Costs', text: 'A task shows what it has cost, if its agent reports it. You can give a task a budget of time or dollars. The agent plans with it, but nothing stops when it is used up.' },
      { name: 'Teams', text: 'A team can share a board on a server that one of its members runs. The agents of each member run on their own computer, with their own accounts.' },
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
  description: 'Wallfacer 在本地电脑上运行编程 agent：编写任务，由 agent 完成，评审后合并更改。每个步骤都可以选择是否自动进行。',
  nav: { guide: '指南', changelog: '更新日志', github: 'GitHub 上的 Wallfacer', theme: '切换浅色与深色', skip: '跳到正文' },
  english: '（英文）',
  doc: {
    overview: '总览', pages: '页面', allPages: '全部页面', contents: '本页内容', nextPages: '前后页面', previous: '上一页', next: '下一页', source: '在 GitHub 上查看本页',
    about: { guide: '怎样使用 Wallfacer：指南的全部页面，按建议的阅读顺序排列。', reference: 'Wallfacer 的内部结构，写给修改它的人。', changelog: 'Wallfacer 每个版本的变化。' },
    versions: '版本', download: (version) => `下载 ${version}`,
    diagram: '放大图示', picture: (name) => `放大图片：${name}`,
  },
  copy: { label: '复制', done: '已复制', failed: '已选中，请手动复制' },
  hero: {
    title: ['放心时，它自主完成。', '不放心时，你全程掌控。'],
    text: 'Wallfacer 在本地电脑上运行编程 agent：编写任务，由 agent 完成，评审后合并更改。开始、评审和合并也可以自动进行。Wallfacer 是开源软件。',
    guide: '阅读指南',
    runs: '支持',
  },
  demo: {
    label: '控制台演示',
    cases: [
      { icon: 'merge', name: '从需求到上线', short: '上线', films: [
        { film: 'ship', parts: [
          { title: '说出需求', text: 'Agent 阅读代码，并建议一个任务。' },
          { title: 'Agent 开始工作', text: '它使用独立的项目副本，原来的文件不会变。' },
          { title: '评审更改', text: '评论某一行，agent 会接着修改。' },
          { title: '合并', text: '更改提交后，合并到项目的分支。' },
          { title: '发布', text: '选择版本号。发布说明已经根据更改写好。' },
        ] },
      ] },
      { icon: 'board', name: '管理任务', short: '任务', films: [
        { film: 'inbox', page: 'docs/inbox/', name: '收件箱', text: '所有项目里等待处理的事情，都在这里。回答 agent 的问题后，它会立即继续。' },
        { film: 'board', page: 'docs/board/', name: '看板', text: '写下任务，然后开始。同样的任务也可以显示成列表。' },
        { film: 'models', page: 'docs/configuration/#models', name: '模型', text: '<b>自动</b>使用默认模型。对话和任务都可以另选。' },
        { film: 'agents', page: 'docs/agent-graph/', name: 'Agent', text: '选择哪些 agent 处理任务、按什么顺序、由谁检查谁。' },
        { film: 'automation', page: 'docs/automation/', name: '自动', text: '开始、修复、合并和发布都可以自动进行，每一项单独开启。' },
      ] },
      { icon: 'review', name: '评审和交付', short: '评审', films: [
        { film: 'review', page: 'docs/workspaces/#review', name: '评审', text: '合并之前，由其他 agent 检查。每个问题和对应的回答都看得到，也可以一次全部修复。' },
        { film: 'preview', page: 'docs/preview/', name: '预览', text: '试用更改前后的应用，也可以切换成手机宽度。' },
        { film: 'sync', page: 'docs/workspaces/#branches', name: '同步', text: '取回新的提交，并推送本地提交。遇到冲突由 agent 解决。' },
        { film: 'shipping', page: 'docs/shipping/', name: '交付', text: 'Pull request 和它们的检查，以及还没有发布的更改。' },
        { film: 'errors', page: 'docs/shipping/#in-production', name: '错误', text: '把线上错误变成任务。' },
      ] },
      { icon: 'plan', name: '提前规划', short: '规划', films: [
        { film: 'plan', page: 'docs/plan/', name: '规划', text: '写清楚要做什么。关系图显示谁依赖谁。' },
        { film: 'schedule', page: 'docs/schedule/', name: '日程', text: '日历中的日程，以及 agent 为它们做什么。定期任务会反复开始。' },
        { film: 'notes', page: 'docs/notes/', name: '笔记', text: '录下会议。Agent 整理内容，并建议任务。' },
        { film: 'whiteboard', page: 'docs/whiteboard/', name: '白板', text: '画出来。Agent 根据图建议任务，或者写设计文档。' },
      ] },
      { icon: 'routines', name: '日常使用', short: '日常', films: [
        { film: 'files', page: 'docs/files/', name: '文件', text: '阅读和编辑代码。对某一行的评论可以发给 agent。' },
        { film: 'search', page: 'docs/configuration/#in-the-search', name: '搜索', text: '任务、对话、设计文档、文件、笔记、日程和指南，一处搜索。' },
        { film: 'terminal', page: 'docs/workspaces/#the-terminal', name: '终端', text: '在项目文件夹里打开的命令行。' },
        { film: 'usage', page: 'docs/oversight/#the-workspace', name: '用量', text: '按日期、工作类型和状态统计费用。' },
        { film: 'phone', page: 'docs/other-devices/#on-a-phone', name: '手机', text: '在手机上回答、评审和合并。' },
      ] },
    ],
    read: '指南里的说明', play: '播放', pause: '暂停', large: '铺满窗口', back: '返回', use: '自己操作控制台',
  },
  way: {
    title: '从想法到发布',
    text: '小的更改直接写成任务，大的更改从对话或设计文档开始。',
    steps: [
      { name: '想法', text: '和读过代码的 agent 讨论，或者从会议笔记开始。' },
      { name: '设计文档', text: '写清楚要做什么，作为 Markdown 文件保存在仓库里。' },
      { name: '任务', text: '把设计文档拆分成任务。任务可以等待其他任务，并写明怎样检查结果。' },
      { name: '代码', text: '多个 agent 可以同时工作，数量可以设定。' },
      { name: '评审', text: '合并之前，可以运行测试，也可以由其他 agent 评审。' },
      { name: '发布', text: '更改在本地合并、推送，或者作为 pull request 提交。用版本标签发布，或者由项目从分支自动部署。' },
    ],
  },
  autonomy: {
    title: '选择哪些步骤自动进行',
    text: '每个开关把一个步骤交给 Wallfacer。新的工作区里全部关闭。可以在这里试一试：',
    switches: [
      { id: 'issues', name: 'Issue 转任务', text: '把 GitHub 或 Linear 上带有指定标签的 issue 变成任务' },
      { id: 'errors', name: '错误转任务', text: '把线上的每个新错误变成任务' },
      { id: 'implement', name: '开始', text: '自动开始待办任务' },
      { id: 'repair', name: '修复', text: '修复 GitHub 上未通过的检查，并回应评审意见' },
      { id: 'submit', name: '合并', text: '合并已完成的任务。如果设置了钩子或 agent 评审，则要先通过' },
      { id: 'release', name: '发布', text: '检查通过后，随每次合并、每天或每周发布新版本' },
    ],
    steps: [
      { id: 'create', name: '新建任务' }, { id: 'start', name: '开始任务' }, { id: 'check', name: '检查结果' },
      { id: 'repair', name: '修复未通过的检查，回应评审意见' }, { id: 'accept', name: '验收结果' }, { id: 'release', name: '发布新版本' }, { id: 'failed', name: '查看失败的任务' },
    ],
    by: { you: '人工完成', wallfacer: '自主完成', nobody: '无人处理' },
  },
  facts: {
    title: '数据、模型和费用',
    rows: [
      { name: '数据', text: 'Wallfacer 是单个程序。任务、历史和设置保存在本地的 <code>~/.latere</code> 中，不需要注册 Wallfacer 账号。' },
      { name: '模型', text: '使用已有的账号：Latere、Claude、OpenAI、Grok Build、其他服务商，或者本地模型。可以为所有任务选一个模型，也可以为单个任务另选。' },
      { name: '权限', text: 'Agent 以当前用户账号的全部权限运行。请只在信任的电脑上运行 Wallfacer。' },
      { name: '费用', text: '任务会显示已经产生的费用，前提是所用的 agent 会报告费用。可以给任务设定时间或金额的预算。Agent 会按预算安排工作，但预算用完时不会自动停止。' },
      { name: '团队', text: '团队可以共用一个看板，它放在由某个成员运行的服务器上。每个成员的 agent 在自己的电脑上运行，使用自己的账号。' },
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
  footer: { by: '作者', author: '欧长坤', guide: '指南', reference: '技术参考', changelog: '更新日志', releases: '发布版本', license: 'MIT 许可证' },
};
