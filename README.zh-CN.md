# AgentTeam

[English](README.md) · **简体中文** · [下载 Docker 镜像](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

项目在办公室的电脑上，也可以从浏览器接着聊。遇到跨岗位的任务，给小队一个目标，审核分工，再点开像素办公室里的角色查看进展。服务部署在你自己的服务器上，每台电脑使用自己的 Codex 和模型服务。

![协调员、写作和评审一起准备试玩说明](docs/screenshots/pixel-office.png)

### 可以做什么

- **继续会话。** 选择电脑和项目，打开已有会话，发送附件，下载会话生成的文件。
- **组织小队。** 24 个内置固定小队涵盖游戏本地化、版本发布、招聘面试和财务月结等工作。每个模板都有角色、步骤和依赖关系，也可以让协调员自动选人。
- **查看进度。** 先审核草案，再查看任务依赖和工位会话。完成后可以阅读汇总、下载交付物。
- **自定义角色。** 从 53 个内置角色起步，保存自己的角色版本，分享小队模板。每个账号分别管理自己的设备、会话和审批，页面可随时切换中英文。

![角色库展示不同角色的职责和编辑入口](docs/screenshots/role-library.png)

### 本机体验

**Docker Hub** 提供已构建的 Linux AMD64 镜像。[查看镜像标签](https://hub.docker.com/r/xooooxx/agentteam/tags)

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.1.0
```

**Docker Compose** 会从源码构建镜像，并将工作区保存在命名卷中。

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

打开 `http://127.0.0.1:8080`，输入用户名与至少 12 个字符的密码，点击“创建账号”。

**Docker 离线部署**适合不能直接拉取镜像的内网服务器。下载 Linux AMD64 镜像和校验文件，在下载目录运行以下命令。[镜像与校验文件](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.1.0)

```sh
sha256sum -c agentteam-0.1.0-linux-amd64.tar.sha256
docker load -i agentteam-0.1.0-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.1.0
```

**源码运行**需要 Go 1.26 或更新版本。在项目目录运行 `go run ./cmd/agentteam`，或用 `go build -trimpath -o agentteam ./cmd/agentteam` 编译独立程序。网页资源已随程序内置。

### 让内网电脑接入

1. 给服务器配置内网域名，确保浏览器和执行 Codex 的电脑都能解析并访问。跨电脑使用 HTTPS。如果使用内部 CA，浏览器和 Codex 客户端都需要信任它的根证书。
2. 在 `compose.yaml` 旁的 `.env` 文件写入 `AGENTTEAM_ORIGIN=https://team.example.com`，将域名换成实际地址，运行 `docker compose up -d --build`。使用独立程序时运行 `./agentteam -listen 127.0.0.1:8080 -origin https://team.example.com -data ./data`。
3. 在同一服务器将所有路径反向代理至 `127.0.0.1:8080`，支持 WebSocket 升级和流式响应。以下 Caddy 配置使用内部 CA。

```caddyfile
team.example.com {
    tls internal
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```

4. 通过 HTTPS 地址登录并添加终端。在**要接入的电脑**上，以平常使用 Codex 的系统账号运行绑定命令。命令含设备凭据，请妥善保管。Windows 选择桌面安装时请先保存工作。Linux/macOS 仅用 CLI 时，在同一系统用户和 Codex 配置目录下保持 `codex app-server --listen unix://` 运行。
5. 终端上线后同步历史并打开会话。在网页移除终端即可撤销设备访问权限。

注册默认向能访问此服务的人开放。可通过内网或反向代理限定访问范围。备份时停服并备份整个数据卷，包括里面的密钥。一个数据卷供一个服务实例使用。

### 认识更多智能体协作项目

如果你喜欢在像素办公室里安排分工，也可以看看这三个项目怎样处理角色、流程和编程任务。

- 想用代码给智能体分配角色、组织小队，可以看看 [CrewAI](https://github.com/crewAIInc/crewAI)。
- 想让工作流暂停等待人工决定，再从保存的状态继续，可以看看 [LangGraph](https://github.com/langchain-ai/langgraph)。
- 对能动手完成软件开发任务的编程智能体感兴趣，可以看看 [OpenHands](https://github.com/OpenHands/OpenHands)。

如果更喜欢用一句话把工作交给助手，可以用腾讯的 [Marvis（马维斯）](https://marvis.qq.com/) 远程处理电脑上的文件，用 [Grok Bot](https://x.ai/news/introducing-grok-bot) 发消息委派任务，在云电脑上与 Meta 的 [Muse](https://muse.ai/) 一起工作，或在 Slack 讨论串中跟进 [Orca Bot](https://orca.dev/changelog) 的编程任务。

### 一起改进

欢迎通过 [Issues](https://github.com/xO-ox-ai/AgentTeam/issues) 提交问题或建议新的固定小队。要提交修改，可 Fork 仓库，在分支上开发后发起 Pull Request。提交前运行 `go test ./...` 和 `go vet ./...`。将 `AGENTTEAM_CODEX_EXE` 设为兼容的官方 Codex 可执行文件路径，可运行使用隔离配置目录和本地模型测试服务的 `TestOfficialExecutorEndToEnd`。

[MIT License](LICENSE) · [Docker Hub](https://hub.docker.com/r/xooooxx/agentteam)
