// Fixed sentences of the server, word for word as in internal/. One that is missing here is
// shown in English.
export const answers = {
  // Any request
  'The request is too large.': '请求太大。',
  'The request is not valid.': '请求无效。',
  'Sign in to do this.': '请先登录。',
  'This request came from another website and was blocked.': '这个请求来自另一个网站，已被拦截。',
  'Live updates are not available. Reload the page to see changes.': '无法实时更新，请重新加载页面查看变化。',
  'Sign in, or open the page with ?token= followed by the server key.': '请登录，或者在网址后加上 ?token= 和服务器密钥。',
  'The task or routine was not found. Reload the page.': '找不到这个任务或定期任务，请重新加载页面。',
  'This folder is not in the workspace. Reload the page.': '这个文件夹不在工作区中，请重新加载页面。',

  // Sign-in and devices
  'This code is wrong or has expired. Create a new one in the settings on your computer.': '验证码有误或已过期，请在电脑的设置中重新生成。',
  'This device is no longer connected.': '这台设备已断开连接。',
  'The devices could not be loaded. See the server log.': '无法加载设备，请查看服务器日志。',
  'The change could not be saved. See the server log.': '无法保存更改，请查看服务器日志。',
  'Enter a server address such as https://wallfacer.example.com, without a path.': '请输入服务器地址，例如 https://wallfacer.example.com，不要带路径。',
  'This server does not support signing in with a code.': '这台服务器不支持用验证码登录。',
  'The sign-in service did not return a code. Check the network and try again.': '登录服务没有返回验证码，请检查网络后重试。',

  // Workspaces and folders
  'Enter a whole number, 0 or more. Leave it empty to use the default.': '请输入 0 或更大的整数，留空则使用默认值。',
  'This workspace was not found. It may have been deleted.': '找不到这个工作区，可能已被删除。',
  'Choose at least one folder.': '请至少选择一个文件夹。',
  'A folder of the workspace was not found on this computer. Choose another one.': '这台电脑上找不到工作区的一个文件夹，请另选一个。',
  'This repository is no longer in the workspace.': '这个仓库已不在工作区中。',
  'Enter the full path of the folder, such as ~/code/tally.': '请输入文件夹的完整路径，例如 ~/code/tally。',
  'No folder found at this path.': '这个路径上没有文件夹。',
  'This is a file. Enter the path of a folder.': '这是一个文件，请输入文件夹的路径。',
  'This folder cannot be read. Check its permissions, or choose another one.': '无法读取这个文件夹。请检查它的权限，或另选一个。',
  'The workspaces could not be read. See the server log.': '无法读取工作区，请查看服务器日志。',
  'The workspace could not be saved. See the server log.': '无法保存工作区，请查看服务器日志。',
  'The workspace could not be opened. See the server log.': '无法打开工作区，请查看服务器日志。',
  'The workspace could not be deleted. See the server log.': '无法删除工作区，请查看服务器日志。',

  // Branches
  'This folder is not in the workspace.': '这个文件夹不在工作区中。',
  'This folder is not a git repository.': '这个文件夹不是 git 仓库。',
  'Enter a valid branch name, without spaces, two dots in a row or a dash at the start.': '请输入有效的分支名：没有空格，没有连续两个点，也不以短横开头。',
  'A rebase, merge, cherry-pick or revert is in progress in this folder. Finish or abort it first.': '这个文件夹中正在进行变基、合并、拣选或还原，请先完成或中止。',
  'A task is being merged in this repository. Try again in a moment.': '这个仓库正在合并一个任务，请稍后重试。',
  'The branches could not be listed.': '无法列出分支。',
  'The branch was not switched.': '没能切换分支。',
  'The branch was not created.': '没能新建分支。',
  'This repository is already syncing.': '这个仓库已经在同步。',
  'This branch does not track a remote branch. Push it once with `git push -u origin HEAD`.': '这个分支没有对应的远程分支，请先用 `git push -u origin HEAD` 推送一次。',
  'The fetch failed. Check your connection and your access to the remote repository.': '获取失败，请检查网络和你对远程仓库的权限。',
  'The push failed.': '推送失败。',
  'Git reported an error. The server log has the details.': 'Git 报告了错误，详情在服务器日志中。',

  // Search and docs
  'Enter at least two characters.': '请至少输入两个字。',
  'This page was not found.': '找不到这个页面。',
};
