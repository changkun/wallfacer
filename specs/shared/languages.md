---
title: Wallfacer in Several Languages
status: validated
depends_on:
  - specs/shared/console-redesign.md
  - specs/shared/website-demo.md
affects:
  - frontend/src/i18n/
  - frontend/scripts/i18n/
  - frontend/tests/languages.test.ts
  - frontend/src/lib/format.ts
  - frontend/src/settings/AppearanceTab.vue
  - frontend/scripts/ui-shots/
  - frontend/demo/
  - site/src/client/
  - docs/guide/zh/
  - site/src/docs.ts
  - site/test/languages.test.ts
  - docs/internals/languages.md
effort: large
created: 2026-12-30
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Wallfacer in Several Languages

## Problem

The console and the guide speak English only. A person who thinks in another language reads each
label twice, and the website, whose start page is in Chinese as well, leads them into an English
product.

## What a person sees

- The console speaks the language of the browser when it has it, and English when not. It has
  English and Chinese (Simplified). Every Chinese of a browser gets the one there is.
- **Settings › General** has a row **Language** with **Automatic**, **English** and **中文**. A
  choice loads the page again and holds for this browser, as the theme does. Tabs that are open
  already take it with their next load.
- The demo on the website speaks the language of the page around it.
- The guide and the changelog are in the same languages. The console opens the guide in its own
  language, and on the website each page leads to the same one in the other. The technical
  reference, for people who change Wallfacer, is in English.
- Dates, times, durations, numbers and lists are written as the language writes them.
- What a person or an agent wrote is never changed. Names of products, commands, paths and keys
  stay as they are.
- A sentence of the server that has no translation is shown in English.

## How a text is looked up

```mermaid
flowchart LR
  page["a page, in plain English<br/>board/BoardPage.vue"] --> rewrite["rewrite()<br/>scripts/i18n/page.ts"]
  script["a script<br/>t('Inbox')"] --> look
  rewrite -->|"build and tests"| look["t(), tn(), inLanguage()<br/>src/i18n/index.ts"]
  server["a sentence of the server"] -->|"fromServer()"| look
  tables["one table for each folder<br/>src/i18n/zh/"] -->|"one file, loaded first"| look
  rewrite --> test["tests/languages.test.ts"]
  script --> test
  tables --> test
```

**The English text is the key.** `src/i18n/zh/` has an entry for each English text. English has no
table: the key is the text.

**A template is plain English.** The build finds the texts in it and has them looked up, before the
plugin of Vue sees the page. Vitest and the demo of the website use the same plugin.

| In the template | The message |
|---|---|
| `<p>No tasks yet.</p>` | `No tasks yet.` |
| `title="New task"`, and each other attribute that is read (`scripts/i18n/texts.ts`) | `New task` |
| `Runs {{ n }} of {{ all }}` | `Runs {0} of {1}` |
| `Press <kbd>K</kbd> to search.` | `Press {0} to search.` The element stands in its place, wherever the other language has that. |
| `It is <b v-if="on">on</b><i v-else>off</i>.` | `It is {0}.`, `on` and `off` |
| An icon or a button before or after a text | Not part of the message |
| `code`, `pre`, `kbd`, `textarea`, and whatever has `translate="no"` | None |

What is on the page in English stays the same to the letter: a message with elements in it is put
together by a component that adds no element of its own.

**A script asks for it.** `t('Inbox')`, `t('Open {0}', name)`, and `tn(n, '{0} task', '{0} tasks')`
for a number. A language without a form for one, such as Chinese, has an entry for the second text
only. An English text with two meanings says which: `t('Search', { as: 'place' })` has the entry
`Search|place`.

**The language is fixed while a page lives.** `page.ts` chooses it, loads its table, sets `<html
lang>`, and only then loads the console. So a constant of a module can hold a translated text, and
nothing has to be computed again. A text that is looked up earlier stops the start with its name.

**A table belongs to a folder.** `zh/board.ts` has the texts that only `src/board/` has, `zh/shared.ts`
those of several folders, and `zh/answers.ts` the sentences of the server, word for word.

## What keeps it whole

`tests/languages.test.ts` reads every page and script as the build does. It fails when

- a text has no entry, or an entry no text;
- a translation lacks a place of the English text, or has another one;
- a text has two entries, or its entry is in the wrong table;
- a script shows a text that is not looked up. What no person reads is listed in
  `scripts/i18n/plain.txt`, and names that every language keeps in `scripts/i18n/names.txt`;
- a sentence in `answers.ts` is not one of the server, or of its stand-in in the demo;
- a translation has a word or a sign that the language does not use here.

`UI_LANG=zh make ui-test` opens every screen in Chinese, and CI does so beside the English ones.

## The guide and the changelog

`docs/guide/zh/board.md` is the Chinese page beside `docs/guide/board.md`, and `CHANGELOG.zh.md`
stands beside `CHANGELOG.md`.

```mermaid
flowchart LR
  en["docs/guide/board.md"] --> pair{"the same address,<br/>the same names of sections"}
  zh["docs/guide/zh/board.md"] --> pair
  pair -->|"/api/docs/guide/board?lang=zh"| console["the console<br/>/docs/guide/board"]
  pair -->|"docs/board/ and zh/docs/board/"| site["the website"]
  en --> test["site/test/languages.test.ts"]
  zh --> test
```

**A page has one address in every language**, and a section the name of the English one, given by its
place in the page. A link leads to the same section whatever the language, from the console too, and
is written alike in both files.

**A test compares the two**: pages, sections, links, pictures, tables, lists, commands and numbers, and
each name of a button that the console has. So a sentence can be written as Chinese says it, and
nothing that a reader needs can be lost.

**A version finds its text by its place in the changelog**, counted from the oldest. The release turns
`Unreleased` of the English file into the section of the version, and knows nothing of the other file.

## How Chinese is set

- The characters are those of the system: PingFang SC, Noto Sans SC or Microsoft YaHei, after Inter.
- No letter spacing, and no last line of a single character.
- 24 hours, `12月25日`, `3 分 20 秒`, `5 分钟前`, `昨天`.
- Plain and short, as other software says it. No 您, no exclamation mark and no dash. A space stands
  between Chinese and Latin letters or digits, and the punctuation is that of Chinese. Only a shortcut
  or a count on a button stands in ( ).
- A text names the thing and leaves out whose it is: 合并到项目的分支, and not 合并到你的分支. 你 stays where the
  person is told apart from others or from an agent, as in 指派给你 or 由你负责的任务.
- A button is a verb of two to four characters, a heading a noun, and a state 已完成, 进行中 or 失败.
- What was tried and failed says 未能, as in 未能保存任务. What cannot be done, read or reached says 无法,
  as in 无法加载任务. Then comes what the person can do.

## Terms

| English | Chinese | English | Chinese |
|---|---|---|---|
| accept (the result of a task) | 验收 | key | 密钥 |
| account | 账号 | lead of a project | 项目负责人 |
| agent | agent | library | 资料库 |
| | | merge | 合并 |
| archive | 归档 | model | 模型 |
| artifact | 成果 | Ideas (the entry of the sidebar) | 想法 |
| assign, take, take over | 指派, 领取, 接手 | new, create | 新建, at another service 创建 |
| assignee | 负责人 | nobody, unassigned | 未指派 |
| automation | 自动 | notes | 笔记 |
| backlog | 待办 | organization | 组织 |
| blocked (by the browser) | 阻止 | phone | 手机 |
| blocked by, blocks | 依赖, 被依赖 | plan | 规划 |
| board | 看板 | post (a comment, a reply) | 发表 |
| branch | 分支 | preview | 预览 |
| break down | 拆分 | production | 线上 |
| budget | 预算 | project | 项目 |
| bug | 缺陷 | pull request | pull request |
| cancelled | 已取消 | rebase | 变基 |
| chat | 对话 | release | 发布, a version 版本 |
| code (to enter) | 验证码 | review, reviewer | 评审, 评审者 |
| comment | 评论 | routine | 定期任务 |
| commit | 提交 | schedule, event | 日程 |
| conflict | 冲突 | search | 搜索 |
| copy, duplicate | 复制, 创建副本 | set up, setup | 配置 |
| cost | 费用 | settings | 设置 |
| dependency | 依赖 | shipping | 交付 |
| device | 设备 | sign in, sign out | 登录, 退出登录 |
| dictate | 听写 | spec | 设计文档 |
| dispatch | 派发 | start | 开始 |
| docs | 文档 | sync | 同步 |
| done | 已完成 | task | 任务 |
| error | 错误 | terminal | 终端 |
| failed | 失败 | token (for access) | 访问令牌, of a model token |
| files | 文件 | transcription | 转写 |
| fix | 修复 | usage | 用量 |
| hook | 钩子 | waiting (for the person) | 等待处理 |
| in progress, running | 进行中 | whiteboard | 白板 |
| inbox | 收件箱 | workflow | 工作流 |
| instructions | 指令 | workspace | 工作区 |
| issue | issue | worktree | 工作副本 |

Words that are close to each other, and what each one is for:

| Chinese | Said when |
|---|---|
| 评审 | A person or an agent reads a change and judges it |
| 检查 | A command, a hook or a program finds out whether something holds |
| 验收 | The person takes the result of a task |
| 批准 | A person agrees to a pull request or a release |
| 查看 | Somebody only looks |
| 负责人 | The person of a task |
| 项目负责人 | The lead of a project |
| 等待处理 | Something goes no further before the person has done something |
| 等待 | It goes on by itself, once something else has happened |
| 依赖 | A task or a spec needs another one first |

## Decisions

### The English text is the key

| Way | What speaks for it | Why not |
|---|---|---|
| Names as keys, `board.empty.title`, with vue-i18n | Widely known; English can change without the others | Every page is read through names, each text needs a name, a search for what is on the screen leads to a table, and all 1,400 texts have to be moved by hand |
| **The English text** | A page reads as it looks, a search finds it, and a page that is not translated yet works | A change of the English text needs one in each table, and the test names it |

A change of the English text is nearly always a change of what is said, so its translation has to be
looked at in any case.

### The build looks up the texts of a template

| Way | What speaks for it | Why not |
|---|---|---|
| `{{ t('…') }}` around each text | Nothing happens out of sight | Some 1,000 calls in the templates, sentences with a link in them cut into pieces, and nothing tells of a call that was forgotten |
| **The build finds them** | Pages stay as they are, a sentence stays whole, and none can be forgotten | A step more between a page and what runs, which the tests hold to the same page in English |

### The console translates, and the server speaks English

| Way | What speaks for it | Why not |
|---|---|---|
| The server translates by `Accept-Language` | Each answer is ready | Two places with tables, answers that differ by who asks, and logs in several languages. The command line and other programs read the same sentences |
| **The console looks the sentence up** | One place for all texts, and the server knows nothing of it | A sentence with values in it is known by the words around them, so a changed word on the server needs a changed key. A test names each key that the server does not say |

### A change of the language loads the page again

| Way | What speaks for it | Why not |
|---|---|---|
| Everything computed again at once | No load | Each constant with a text becomes a function, in most files, for something that a person does once |
| **Load again** | Constants stay constants | What was written and not saved is lost, as with every load, except for the drafts that the console keeps |

### A page of the guide is a file of its own in each language

| Way | What speaks for it | Why not |
|---|---|---|
| Paragraphs as keys, as with the texts of the console | One list of what is missing | A page cannot be written as a whole, and nobody can read it in the repository |
| One file with both languages | They change together | Twice the length for everybody who reads it, and GitHub shows both |
| **A file for each** | Each reads as a page, on GitHub too | A change of one needs one of the other, and the test says so for all but the wording |

## Assumptions

- A table fits into one file that is loaded at the start. All of Chinese is some 40 KB compressed.
- A person changes the language in Settings, where nothing half written is open.

## Left out

- Languages that are written from right to left. They need another look at every screen.
- The technical reference in other languages. It is for people who read the code, which is in English.
- What agents write: they answer in the language of the person who writes to them.

## Steps

1. The look-up, the build, the tests and the choice. This is built.
2. The texts of every folder of the console. This is built.
3. The guide, its pictures and the changelog in Chinese. This is built.
4. CI runs the checks of the screens in Chinese as well. This is built.
