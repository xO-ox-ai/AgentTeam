# WorkBuddy 本地助理

[English](#english)

从 AgentTeam 左侧「我的终端」旁点 **＋ → 接入 WorkBuddy**。先在电脑上登录要连接的 WorkBuddy 账号，保持本地助理运行。

### 第一步　准备应用信息

管理员已开通的站点只需点 **下一步**。如果页面提示获取编号和密钥，请选择适合你的方式。

- **已有应用**。在 [Buddy 应用列表](https://open.workbuddy.cn/buddy-app/all) 选择自己的应用，核对应用编号（Client ID），找到创建时保存的应用密钥（Client Secret）。完整密钥只显示一次，遗失后请联系 WorkBuddy 平台处理。
- **新建应用**。先看引导中列出的两项权限，点 **复制地址**。再点 **打开 WorkBuddy 应用列表**，在新标签页点 **创建应用**。若登录后回到首页，选「快速开始」左起第一项 **Buddy 应用**。填写头像、名称和简介，在「授权列表」勾选读取本地助理状态和消息记录、给本地助理发消息，将地址粘贴到「授权回调 URL」。创建后先保存应用编号和密钥，再关闭页面。[官方创建说明](https://open.workbuddy.cn/docs/buddy-app#%E6%A8%A1%E5%9D%97%201%EF%BC%9A%E5%88%9B%E5%BB%BA%E5%BA%94%E7%94%A8)
- **请管理员开通**。点 **复制开通说明** 并发给管理员。管理员开通后再点 **下一步**，本站会检查开通状态，无需向管理员索取密钥。

打开应用列表不会推进引导。准备好两项信息后回到引导点 **下一步**。已经保存两项信息的用户可直接继续。

### 第二步　确认授权

个人应用用户在这里填入编号和密钥。若平台要求审核，请等应用可用后再继续。点 **前往 WorkBuddy 授权**，在官方页面确认账号和权限。请使用与电脑上相同的 WorkBuddy 账号。取消授权后可以在本步重试，个人应用需要重新粘贴信息。

### 第三步　检查连接

返回后页面会自动检查本地助理。看到「已连接 WorkBuddy」就点 **开始对话**。若电脑离线，确认电脑上的 WorkBuddy 已登录并正在运行，再点 **重新检测**。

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

Open WorkBuddy on the PC and keep your assistant running. In AgentTeam, select **＋ → Connect WorkBuddy** next to your terminals.

### 1. Get the app details

If your administrator has configured the site, select **Next**. Otherwise choose the option that fits your situation.

- **Existing app**. Select your app in the [Buddy app list](https://open.workbuddy.cn/buddy-app/all), check the Client ID and find the Client Secret saved at creation. The full secret appears only once. If you lost it, contact WorkBuddy support.
- **New app**. Check the two required permissions and select **Copy URL** before opening the app list. In the new tab, select Create app (创建应用). If you see the home page, select the first tile under 快速开始, **Buddy 应用**. Add a picture, name and description. Under 授权列表 enable reading local assistant status and messages and sending messages. Paste the complete URL into 授权回调 URL. Save the Client ID and Client Secret before closing the page. [Official setup guide](https://open.workbuddy.cn/en/docs/buddy-app)
- **Ask admin**. Copy the setup note for your administrator. Once they finish, select **Next** to check whether the site is ready. You’ll only need to authorize your own account.

The app list opens in a new tab and the guide stays on this step. Once you have the two values, return here and select **Next**.

### 2. Authorize

If you use a personal app, enter the two values here. Wait for approval if needed. Select **Authorize in WorkBuddy** and confirm the same account used on the PC. If you cancel, you can retry from this step. Personal app users must paste both values again.

### 3. Check the connection

The guide checks the local assistant automatically when you return. Select **Open conversation** or, if the PC is offline, sign in on the PC and select **Check again**.

Use the configured HTTPS site address. The callback ends in `/api/workbuddy/callback`. A loopback address also works for testing if the platform accepts it. The [API guide](https://open.workbuddy.cn/docs/openapi) covers `user.localassistant.readable` and `user.localassistant.invokable`.

Site administrators can set `AGENTTEAM_WORKBUDDY_CLIENT_ID` and `AGENTTEAM_WORKBUDDY_CLIENT_SECRET` in the server environment and recreate the container with its existing data volume. Each user grants consent separately. Without a site app, enter your own app credentials on a trusted instance. The server encrypts them per account after authorization. Never include secrets in chat, scripts or source control. Exclude callback query strings and request bodies from proxy logs. Authorization attempts expire after ten minutes. Preserve the server key with the data volume. **Disconnect** deletes the local credentials. Revoke the grant in WorkBuddy as well to remove platform access.

Open **WorkBuddy local assistant** in the sidebar to see the last 20 messages or send a text task. A task can perform actions on the PC. While visible, the panel checks for a reply for up to two minutes. Check history before resubmitting a task with uncertain delivery. Review approvals and attachments in WorkBuddy. This integration addresses the assistant for the authorized account. The API has no PC or existing thread selector. Messages stay separate from Codex terminals and collaboration history.

For Codex shared desktops with Windows sign-in recovery enabled, an observer outside the Store package waits for the current worker to end. It tries the shared launch path once only after a recent idle update handoff, exit of the previous desktop, confirmation of the original binding and registration of a newer official package within three minutes. Ordinary exits, crashes, CLI-only sessions and revoked bindings do not trigger this path. Existing PCs need one repair from terminal diagnostics to install the updated scripts. Use the shared Codex shortcut if the Store event format changes or registration takes longer. Tasks are never replayed on reconnect.
