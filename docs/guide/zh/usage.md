# 用户指南

指南的全部页面，按建议的阅读顺序排列。

## 阅读顺序

<!-- NOTE: The Chinese titles, sections and descriptions of the pages, in the order of
     ../usage.md, which says how this list is read. site/test/languages.test.ts compares
     the two. Run frontend/scripts/gen-docs-index.mjs after editing. -->

### 入门

- [快速开始](getting-started.md)。安装 Wallfacer，完成第一个任务。
- [基本概念](concepts.md)。工作区、任务、设计文档、agent 和工作流分别是什么，怎样配合。

### 使用

- [收件箱](inbox.md)。等待处理的事情，以及每件事的下一步。
- [看板](board.md)。编写任务，开始任务，查看并合并结果。
- [团队](team.md)。所有人共用一个看板：编写、领取和指派任务。
- [预览](preview.md)。启动任务里的应用，合并之前先试用更改。
- [对话](chat.md)。和 agent 讨论项目，让它编写设计文档和任务。
- [规划](plan.md)。编写设计文档，添加评论，再拆分成任务。
- [规划关系图](plan-map.md)。按顺序展示全部设计文档和任务，以及它们在等什么。
- [评论](comments.md)。在设计文档、代码或更改的某一行写评论，由 agent 修改。
- [Agent 和工作流](agent-graph.md)。创建 agent，组合成工作流，并试运行。
- [日程](schedule.md)。接下来的安排、提醒，以及定时开始的工作。
- [日历](calendars.md)。在日程里显示会议，来自 Apple 日历、Google 或 iCal 地址。
- [定期任务](routines.md)。按周期反复开始的任务。
- [笔记](notes.md)。会议上说了什么，以及由此产生的任务和设计文档。
- [白板](whiteboard.md)。用现成的符号画架构图或界面，再交给 agent。
- [文件](files.md)。查看和修改工作区里的文件。
- [成果](artifacts.md)。Agent 制作的幻灯片、报告和图表。

### 管理

- [自动](automation.md)。哪些步骤自动进行，结果怎样检查，以及重试和限制。
- [过程与用量](oversight.md)。agent 做了什么、改了什么，花了多少费用和时间。
- [交付](shipping.md)。验收后的工作怎样进入分支、经过 pull request，最后发布。
- [规则](rules.md)。组织对工作的要求、例外情况和成员的支出。
- [工作区](workspaces.md)。文件夹、分支和工作副本。
- [项目](projects.md)。在一个工作区里分别推进不同的目标。
- [设备](other-devices.md)。在手机或另一台电脑上打开看板。
- [备份](backup.md)。每天备份全部数据，以及怎样恢复。
- [配置](configuration.md)。设置、模型和账号、命令、环境变量和快捷键。

## 开发者

[技术参考](../../internals/internals.md)（英文）介绍架构、HTTP API、任务的各种状态和保存的数据。
