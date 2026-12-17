# WorkBuddy 本地助理

[English](#english)

1. 在电脑上打开 WorkBuddy，登录想连接的账号，保持本地助理运行。在 AgentTeam 左侧「我的终端」旁点 **＋ → 接入 WorkBuddy**。
2. 点 **我已登录，继续**。已开通的站点会直接显示授权说明。点 **前往 WorkBuddy 授权**，在官方页面核对账号和权限。
3. 同意授权后，原页面会自动检查电脑。看到「已连接 WorkBuddy」就点 **开始对话**。若显示离线，在电脑上确认已登录同一账号，再点 **重新检测**。

### 如果提示「本站尚未开通」

公司或团队用户可以点 **请管理员开通 → 复制开通说明**，把说明发给管理员。说明里包含本站地址和需要的权限。开通后，点 **已开通，重新检查**，用自己的账号授权即可。管理员无需把密钥发给任何人。

自己设置时，保留引导页面，在新标签页操作。已有应用编号和密钥可选 **已有应用，直接填写**。

1. 点 **打开 Buddy 应用**，进入[应用列表](https://open.workbuddy.cn/buddy-app/all)。如果登录后回到首页，点「快速开始」左起第一张卡片 **Buddy 应用**，再选择 **创建应用**。
2. 切回引导页查看要填的内容。在平台填写头像、名称和简介。把 **复制地址** 得到的完整地址粘贴到「授权回调 URL」。
3. 在「授权列表」勾选读取本地助理在线状态与消息历史、向本地助理发送消息两项权限。需要对照英文名时，展开引导中的 **查看权限英文名和帮助**。可对照[官方填表示例](https://open.workbuddy.cn/docs/buddy-app#%E6%A8%A1%E5%9D%97%201%EF%BC%9A%E5%88%9B%E5%BB%BA%E5%BA%94%E7%94%A8)。
4. 创建后立即保存应用编号（Client ID）和应用密钥（Client Secret）。**密钥只完整显示一次。** 若平台要求审核，等待应用可用。回到引导页点 **已保存编号和密钥**，粘贴这两项，在 WorkBuddy 确认授权。

### 发送任务

从左侧 **WorkBuddy 本地助理** 查看最近 20 条消息，在线时可以发送文字任务。任务可能触发电脑操作，请先确认内容。发送后在面板可见时最多自动刷新两分钟，也可手动刷新。附件和审批请回到客户端处理。若提示未收到回执，请先核对消息，避免重复执行。

## 应用设置

请用站点配置的 HTTPS 地址访问。授权回调地址以 `/api/workbuddy/callback` 结尾。本机测试也可使用回环地址，须符合平台的回调登记要求。[本地助理 API](https://open.workbuddy.cn/docs/openapi) 需要 `user.localassistant.readable` 和 `user.localassistant.invokable` 两项权限。

- **管理员预配置**。将 `AGENTTEAM_WORKBUDDY_CLIENT_ID` 和 `AGENTTEAM_WORKBUDDY_CLIENT_SECRET` 注入服务运行环境，重建容器并保留数据卷。应用密钥只需管理员提供一次，每位用户独立授权。
- **个人应用**。站点未预配置时，在自己的可信站点页面填入应用的 Client ID 和 Client Secret。授权后按本地账号加密保存。切勿在聊天、Git 或终端绑定脚本中填写密钥。不要把 WorkBuddy 登录密码填入此表单。
- 授权请求会在十分钟后失效。反向代理应避免记录回调查询参数和请求正文。保留服务端存储密钥和数据卷。要换账号，请先**解除绑定**清除本地凭据，必要时另到 WorkBuddy 撤销平台授权。

接入范围取决于授权账号，当前接口未提供按电脑或已有客户端会话选择的参数。该入口单独显示，不参与 Codex 终端的分工、会话恢复或审批。只有在打开面板、检查状态或使用消息功能时才访问 WorkBuddy。消息内容按文本显示，服务不会把它写入本地的协作记录。

## Windows 商店升级后的 Codex 恢复

启用了 Windows 登录自动连接的 Codex 共享桌面会在包外等待原连接进程结束。仅在发现本次运行刚发生商店空闲升级交接、绑定仍匹配、旧桌面已退出、同一官方包已注册更高版本时，才用共享快捷方式相同的启动参数尝试恢复一次。等待注册最多三分钟。手动退出、普通崩溃、纯命令行运行或撤销绑定不会触发恢复。升级服务后，已绑定电脑须在终端诊断页生成并执行一次恢复命令以更新本机脚本。若商店日志格式变化或超时，请双击桌面上的 Codex 共享快捷方式。恢复连接不会自动重放任务。

## English

Open WorkBuddy on the PC, sign in and keep the local assistant running. In AgentTeam, select **＋ → Connect WorkBuddy** next to your terminals. Choose **I’m signed in**. If your site is ready, select **Authorize in WorkBuddy** and confirm the account and permissions on the official page. When you return, the panel checks the PC automatically. Select **Open conversation** or, if the PC is offline, sign in to the same account on your computer and select **Check again**.

If your site needs setup, choose **Ask an admin → Copy setup note** and share the note with your administrator. Once they finish, choose **Check site setup** and authorize your own account. If you already have app credentials, choose **I have app details**.

To set up your own app, keep the guide open while you follow these steps.

1. Choose **Open Buddy Apps** to open the [app list](https://open.workbuddy.cn/buddy-app/all). If you see the home page after signing in, choose the first tile under Quick start (快速开始), **Buddy 应用**, then Create app (创建应用).
2. Add a picture, name and description. Use **Copy URL** in the guide and paste the full address into the callback field (授权回调 URL). In the permissions list (授权列表), select both local assistant permissions. Expand **Permission codes and help** to match the codes or see the [official setup guide](https://open.workbuddy.cn/docs/buddy-app#%E6%A8%A1%E5%9D%97%201%EF%BC%9A%E5%88%9B%E5%BB%BA%E5%BA%94%E7%94%A8).
3. Save the Client ID and Client Secret before closing the page. **The full secret appears only once.** Wait for approval if required. Return to the guide, select **I saved the app details**, enter both values and authorize in WorkBuddy.

Use the configured HTTPS site address. The callback ends in `/api/workbuddy/callback`. A loopback address also works for testing if the platform accepts it. The [API guide](https://open.workbuddy.cn/docs/openapi) covers `user.localassistant.readable` and `user.localassistant.invokable`.

Site administrators can set `AGENTTEAM_WORKBUDDY_CLIENT_ID` and `AGENTTEAM_WORKBUDDY_CLIENT_SECRET` in the server environment and recreate the container with its existing data volume. Each user grants consent separately. Without a site app, enter your own app credentials on a trusted instance. The server encrypts them per account after authorization. Never include secrets in chat, scripts or source control. Exclude callback query strings and request bodies from proxy logs. Authorization attempts expire after ten minutes. Preserve the server key with the data volume. **Disconnect** deletes the local credentials. Revoke the grant in WorkBuddy as well to remove platform access.

Open **WorkBuddy local assistant** in the sidebar to see the last 20 messages or send a text task. A task can perform actions on the PC. While visible, the panel checks for a reply for up to two minutes. Check history before resubmitting a task with uncertain delivery. Review approvals and attachments in WorkBuddy. This integration addresses the assistant for the authorized account. The API has no PC or existing thread selector. Messages stay separate from Codex terminals and collaboration history.

For Codex shared desktops with Windows sign-in recovery enabled, an observer outside the Store package waits for the current worker to end. It tries the shared launch path once only after a recent idle update handoff, exit of the previous desktop, confirmation of the original binding and registration of a newer official package within three minutes. Ordinary exits, crashes, CLI-only sessions and revoked bindings do not trigger this path. Existing PCs need one repair from terminal diagnostics to install the updated scripts. Use the shared Codex shortcut if the Store event format changes or registration takes longer. Tasks are never replayed on reconnect.
