// What an agent makes of the drawing of the example project.
import type { Work } from '../agent';
import { said } from '../film/words';

export const ofTheDrawing: Work = {
  steps: [{ read: 'internal/api/server.go' }, { read: 'specs/core/sync.md' }],
  answer: said(`The file and the page are there. What is red in the drawing is missing, in two steps:

\`\`\`task Send entries to the server
\`agentlog serve\` takes the entries that are new on a computer.
\`\`\`

\`\`\`task Join the entries of two computers
Keep both when they differ. The later correction of an entry counts.
\`\`\``, `文件和页面已经有了，图里红色的部分还没有做，可以分两步完成：

\`\`\`task 把运行记录发送到服务器
\`agentlog serve\` 接收某台电脑上新增的记录。
\`\`\`

\`\`\`task 合并两台电脑的记录
两边不同时都保留。同一条记录以较晚的修改为准。
\`\`\``),
  seconds: 6,
};
