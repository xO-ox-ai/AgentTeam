# AgentTeam

[English](README.md) · **简体中文** · [下载 Docker 镜像](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

项目在办公室的电脑上，也可以从浏览器接着聊。遇到跨岗位的任务，给小队一个目标，审核分工，再点开像素办公室里的角色查看进展。服务部署在你自己的服务器上，每台电脑使用自己的 Codex 和模型服务。

![协调员、写作和评审一起准备试玩说明](docs/screenshots/pixel-office.png)

### 把一次好用的分工留给下一次

比如每次发布都要写玩家公告。你可以让写作角色先起草，把 QA 评审设为后续任务，再加一个人工确认步骤。调整每个角色的职责提示词，把成员、顺序和依赖一起保存成固定小队。下次发布只需选中它，填上新的工作目标。遇到分工之外的问题，还可以允许协调员增补专业角色。

角色和小队都支持导入、导出 JSON。你可以给评审角色创建新版提示词，也可以在编辑器里修改流程，或导入更新后的定义。已启动的协作有自己的角色和流程快照，方便回看当时采用的分工。

**欢迎把好用的角色脚本贡献回来。** 在角色目录中选定一个版本，导出 JSON，重新导入试用后，把文件放进自己 Fork 的 `community/roles/` 目录并提交 PR。介绍一下它用在哪个任务、预期交付什么。可参考[发布说明评审角色](community/roles/release-notes-reviewer.json)。

### 从社区导入，也把自己的模板分享出去

打开角色目录或固定小队，选择**从社区导入**，预览 GitHub 上的角色提示词或流程，导入后保存为自己的版本。预览和保存后的本地副本都以贡献者的 GitHub 账号署名，例如 `@octocat`。浏览和导入无需 GitHub 账号。浏览器需要能访问 api.github.com，内网也可以导入已下载的 JSON。

![从公开社区目录预览并导入角色](docs/screenshots/community-import.png)

在自己编写的角色版本旁或自己创建的小队中选择**分享到 GitHub**。核对即将公开的内容，然后提交预填的 GitHub 议题。较长的模板可以从分享面板复制 JSON 粘贴到正文。GitHub 会把符合格式的提交写进[共享模板目录](community)。首次使用者可以从面板进入 GitHub 注册；超过 GitHub 议题长度限制的模板可通过 PR 贡献。

### 可以做什么

- **继续会话。** 选择电脑和项目，打开已有会话，发送附件，下载会话生成的文件。
- **组织小队。** 24 个内置固定小队涵盖游戏本地化、版本发布、招聘面试和财务月结等工作。每个模板都有角色、步骤和依赖关系，也可以让协调员自动选人。
- **查看进度。** 先审核草案，再查看任务依赖和工位会话。完成后可以阅读汇总、下载交付物。
- **自定义角色。** 从 53 个内置角色起步，保存自己的角色版本，分享小队模板。每个账号分别管理自己的设备、会话和审批，页面可随时切换中英文。

![角色库展示不同角色的职责和编辑入口](docs/screenshots/role-library.png)

### 本机体验

**Docker Hub** 提供已构建的 Linux AMD64 镜像。[查看镜像标签](https://hub.docker.com/r/xooooxx/agentteam/tags)

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.2.1
```

**Docker Compose** 会从源码构建镜像，并将工作区保存在命名卷中。

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

打开 `http://127.0.0.1:8080`，输入用户名与至少 12 个字符的密码，点击“创建账号”。

**Docker 离线部署**适合不能直接拉取镜像的内网服务器。下载 Linux AMD64 镜像和校验文件，在下载目录运行以下命令。[镜像与校验文件](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.1)

```sh
sha256sum -c agentteam-0.2.1-linux-amd64.tar.sha256
docker load -i agentteam-0.2.1-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.2.1
```

**源码运行**需要 Go 1.26 或更新版本。在项目目录运行 `go run ./cmd/agentteam`，或用 `go build -trimpath -o agentteam ./cmd/agentteam` 编译独立程序。网页资源已随程序内置。

### 存储与外接 PostgreSQL

镜像内置 SQLite 和 Redis。将 `/data` 挂载到持久卷或宿主机目录。账号、设备绑定、会话记录、角色版本和已保存的流程写入 `state.sqlite3`。Redis 缓存历史展示数据，定期写入 `redis/dump.rdb`。已归档文件、使用统计、实例密钥和数据库身份文件也位于 `/data`。每套数据目录和数据库由一个运行中的服务实例使用。

**外接 PostgreSQL** 时，先建立专用空库，为应用账号授予在该库目标 schema 内建表和读写数据的权限，确保容器可访问数据库。

1. 使用项目的 Compose 部署时，新建 `config/config.json`，写入 `{"database":{"type":"postgres"}}`。该目录挂载到容器的 `/config`。
2. 在部署目录的私有 `.env` 中填写下面两项，替换实际账号、密码、主机和数据库名。凭据中的特殊字符需要 URL 编码，应用容器需要信任数据库服务器的证书颁发机构。

```dotenv
AGENTTEAM_CONFIG=/config/config.json
AGENTTEAM_DATABASE_DSN=postgres://agentteam:YOUR_PASSWORD@db.example.com:5432/agentteam?sslmode=verify-full
```

3. 停止旧服务，备份整个数据卷，然后执行 `docker compose up -d --build`。使用预构建镜像时传入相同的环境变量，挂载 `./config:/config:ro` 和原来的 `/data` 卷。直接运行程序时传入 `-config /实际路径/config.json` 和相同的 DSN 环境变量。也可以在受保护的配置文件里直接设置 `database.dsn`。

旧版首次升级会自动将 `state.json` 导入 SQL。从 SQLite 改用新的 PostgreSQL 空库时，服务会从挂载的 SQLite 库迁入记录。如果数据库无法连接或与实例身份不符，服务会停止启动。备份时同时保存 PostgreSQL 和整个 `/data`，包括 `secret` 和 `storage.id`。切回旧后端或旧版本时，恢复升级前对应的整套备份。升级确认后可把旧 JSON 移到受保护的备份目录。

### 让内网电脑接入

**家里只用一台电脑。** 如果 AgentTeam、浏览器和 Codex 都在同一台电脑上，按上面的命令启动容器，打开 `http://127.0.0.1:8080` 即可，无需域名、证书或反向代理。首次使用时，在网页添加终端，再以平时使用 Codex 的系统账号运行绑定命令。支持 Codex 命令行。Linux/macOS 仅使用 CLI 时，需在同一用户和 Codex 配置目录下保持 `codex app-server --listen unix://` 运行。

**服务装在家用服务器，Codex 在另一台电脑。** 默认 Docker 端口只在服务器本机开放。AgentTeam 0.2.1 只接受回环地址作为 HTTP 服务地址，同一 Wi-Fi 下也不能直接使用 `http://192.168.1.10:8080`。如果平时已经用 SSH 登录服务器，可以沿用默认部署，在运行浏览器和 Codex 的电脑上执行下面的命令。替换用户名和服务器 IP，并保持终端开启。

```sh
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 user@192.168.1.10
```

随后在这台电脑打开 `http://127.0.0.1:8080`，按上一步绑定。本机 8080 端口需要空闲。如果浏览器和 Codex 分别在两台客户端上，两台都要在使用期间保持各自的隧道连接。

**手机和多台电脑共用一个内网地址。** 直接跨设备访问使用 HTTPS。家用服务器或 NAS 如果已有带受信任证书的反向代理，可以直接复用。下面给出 Caddy 的配置示例。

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
