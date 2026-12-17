# WorkBuddy 本地助理

[English](#english)

1. 在电脑上打开 WorkBuddy，登录准备绑定的账号，启用本地助理。在 AgentTeam 左侧“我的终端”旁点 **＋ → 接入 WorkBuddy**。
2. 如果站点已配置应用，直接点 **前往 WorkBuddy 授权**。页面将自动跳转至 WorkBuddy。若提示“待配置应用”，先完成下方的应用设置。
3. 在官方页面确认账号和权限。保持同一浏览器登录，返回后页面自动检查在线状态。若离线，在电脑端检查登录后点 **重新检测**。
4. 通过左侧的 **WorkBuddy 本地助理** 查看最近 20 条消息，在线时可以发送文字任务。任务可能触发电脑操作，请先确认内容。发送后在面板可见时最多自动刷新两分钟，也可手动刷新。附件、审批等请回到客户端处理。若提示未收到回执，请先核对消息，避免重复执行。

## 应用设置

在 [WorkBuddy 开放平台](https://open.workbuddy.cn/) 创建可使用[本地助理 API](https://open.workbuddy.cn/docs/openapi) 的 OAuth 应用。把面板里的回调地址原样登记，路径为 `/api/workbuddy/callback`。请选择 `user.localassistant.readable` 和 `user.localassistant.invokable` 两项权限。请用站点配置的 HTTPS 地址访问。本机测试也可使用回环地址，须符合平台的回调登记要求。

- **管理员预配置**。将 `AGENTTEAM_WORKBUDDY_CLIENT_ID` 和 `AGENTTEAM_WORKBUDDY_CLIENT_SECRET` 注入服务运行环境，重建容器并保留数据卷。应用密钥只需管理员提供一次，每位用户独立授权。
- **个人应用**。站点未预配置时，在自己的可信站点页面填入应用的 Client ID 和 Client Secret。授权后按本地账号加密保存。切勿在聊天、Git 或终端绑定脚本中填写密钥。不要把 WorkBuddy 登录密码填入此表单。
- 授权请求会在十分钟后失效。反向代理应避免记录回调查询参数和请求正文。保留服务端存储密钥和数据卷。要换账号，请先**解除绑定**清除本地凭据，必要时另到 WorkBuddy 撤销平台授权。

接入范围取决于授权账号，当前接口未提供按电脑或已有客户端会话选择的参数。该入口单独显示，不参与 Codex 终端的分工、会话恢复或审批。只有在打开面板、检查状态或使用消息功能时才访问 WorkBuddy。消息内容按文本显示，服务不会把它写入本地的协作记录。

## Windows 商店升级后的 Codex 恢复

启用了 Windows 登录自动连接的 Codex 共享桌面会在包外等待原连接进程结束。仅在发现本次运行刚发生商店空闲升级交接、绑定仍匹配、旧桌面已退出、同一官方包已注册更高版本时，才用共享快捷方式相同的启动参数尝试恢复一次。等待注册最多三分钟。手动退出、普通崩溃、纯命令行运行或撤销绑定不会触发恢复。升级服务后，已绑定电脑须在终端诊断页生成并执行一次恢复命令以更新本机脚本。若商店日志格式变化或超时，请双击桌面上的 Codex 共享快捷方式。恢复连接不会自动重放任务。

## English

Open WorkBuddy on the PC, sign in and enable the local assistant. In AgentTeam, select **＋ → Connect WorkBuddy** next to your terminals. Click **Authorize in WorkBuddy**, approve on the official page and return using the same browser. The panel checks whether your assistant is online. If needed, sign in on the PC and select **Check again**.

If setup is required, create an OAuth app on the [developer portal](https://open.workbuddy.cn/). Copy the exact callback URL shown in the panel, ending in `/api/workbuddy/callback`. Enable `user.localassistant.readable` and `user.localassistant.invokable` as described in the [API guide](https://open.workbuddy.cn/docs/openapi). Use the configured HTTPS site address. A local loopback address also works for testing if the platform accepts the redirect.

Site administrators can set `AGENTTEAM_WORKBUDDY_CLIENT_ID` and `AGENTTEAM_WORKBUDDY_CLIENT_SECRET` in the server environment and recreate the container with its existing data volume. Each user grants consent separately. Without a site app, enter your own app credentials on a trusted instance. The server encrypts them per account after authorization. Never include secrets in chat, scripts or source control. Exclude callback query strings and request bodies from proxy logs. Authorization attempts expire after ten minutes. Preserve the server key with the data volume. **Disconnect** deletes the local credentials. Revoke the grant in WorkBuddy as well to remove platform access.

Open **WorkBuddy local assistant** in the sidebar to see the last 20 messages or send a text task. A task can perform actions on the PC. While visible, the panel checks for a reply for up to two minutes. Check history before resubmitting a task with uncertain delivery. Review approvals and attachments in WorkBuddy. This integration addresses the assistant for the authorized account. The API has no PC or existing thread selector. Messages stay separate from Codex terminals and collaboration history.

For Codex shared desktops with Windows sign-in recovery enabled, an observer outside the Store package waits for the current worker to end. It tries the shared launch path once only after a recent idle update handoff, exit of the previous desktop, confirmation of the original binding and registration of a newer official package within three minutes. Ordinary exits, crashes, CLI-only sessions and revoked bindings do not trigger this path. Existing PCs need one repair from terminal diagnostics to install the updated scripts. Use the shared Codex shortcut if the Store event format changes or registration takes longer. Tasks are never replayed on reconnect.
