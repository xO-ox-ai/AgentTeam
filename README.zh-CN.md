# AgentTeam

[English](README.md) · **简体中文** · [下载 Docker 镜像](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

**多个角色，在同一条 Codex 会话里接力。** AgentTeam 可以部署在自己的服务器上。你在浏览器里用老板模式群聊派工，或先审核预定流程。每台电脑运行自己的工具，沿用本机配置的模型服务。

### 0.2.20 更新 · 先获取 WorkBuddy 应用信息，再填写授权

WorkBuddy 接入固定为三步。先选择 **已有应用**、**新建应用** 或 **请管理员开通**。权限和回调地址会显示在应用列表入口之前，打开官网后引导停在当前页。准备好后点 **下一步** 填写并授权，返回时自动检查连接。管理员已开通的站点无需个人填写密钥。[接入指南](docs/workbuddy.md)

### 0.2.19 更新 · 跟着页面连接 WorkBuddy

点 **我的终端 → ＋ → 接入 WorkBuddy**。管理员已开通时，登录、授权、检查连接三步就能开始对话。首次自行开通时，引导会直达 [Buddy 应用列表](https://open.workbuddy.cn/buddy-app/all)，标出首页该点的卡片，提供可复制的回调地址。也可以点 **请管理员开通**，把说明发给管理员。[查看分步说明](docs/workbuddy.md)

### 0.2.18 更新 · 网页授权接入 WorkBuddy

点 **我的终端 → ＋ → 接入 WorkBuddy**，在官方页面确认授权。返回后自动检测电脑端助理，查看最近 20 条消息并发送文字任务。站点可预配置应用，个人也可按引导填写应用凭据。每个账号独立授权，凭据加密保存。发送未收到回执时停止重试，避免重复执行。[接入与解绑指南](docs/workbuddy.md)

Windows 共享启动新增商店空闲升级识别，核验新版本后尝试恢复一次。已有电脑需要更新本机启动脚本。老板模式统一从成员列表下方进入办公桌。

### 0.2.17 更新 · 先核实证据，再决定下一步

一次发布演练中，模型检查模拟目录，发现 Windows 包的校验值不一致，把补验排到了撰写公告之前。**同一个会话、同一轮、两次原生工具调用**。下一位角色能接着看核验结果和调整理由。

- **按需共享上下文。** 两种协作都能勾选「单 Agent 模式」。同一终端、同一项目内的角色轮流接手。需要独立判断时可用盲审。
- **按需加载角色。** 规划时先看协调员和 9 个常用角色，通过 `find_role` 查找其余 45 个专业角色。职责模板重点写容易遗漏的步骤、判断依据和验收方法。
- **限制读取范围。** 支持原生工具的新 Codex 会话可用 `connection_inspect` 检查已授权连接。只读默认开启。工具只接收连接序号，拒绝任意命令、SQL 和凭据。
- **有依据地调整计划。** 发现新证据时，`revise_plan` 可建议调整待办顺序或增加补验。任务卡保留理由，依赖、权限和审批仍然生效。

4 道配对选角题的提示词合计从 16,650 字符降到 3,212 字符，**减少 80.7%**。同组总输入令牌**减少约 12%**。两版各通过 20 项检查，小样本无法证明准确率提升。[查看评测与复现方法](docs/role-evaluation.md) · [上手指南](docs/collaboration-connections.zh-CN.md)

### 0.2.16 更新 · 多个角色共用一个会话

在「新建协作」勾选**单 Agent 模式**。预定流程和老板模式都可以让分析、撰写和评审依次使用同一会话。不同角色保留各自的职责、发言和交付记录。开会和投票也能共用上下文。需要彼此独立的判断时，请用盲审或多会话。

在「设置 → 连接库」保存 SSH、PostgreSQL、MySQL 或 WebDAV 连接。只读默认开启，每次协作单独授权。可用它核实表结构、目录或磁盘用量，再由原角色继续工作。

[配置与安全说明](docs/collaboration-connections.zh-CN.md) · [角色职责写法和验证方法](docs/role-skills.md)

### 0.2.15 更新 · 交互图表和技能提示

在会话、协作和办公室的 HTML 结果上点「交互预览」，可操作文件自带的滑杆、图例和联动提示。在输入框键入 `$` 可选择当前项目可用的技能。[使用与限制](docs/interactive-results.md)

### 0.2.14 更新 · 办公桌和档案室

从成员列表下方进入**老板办公桌**和**档案室**。收到新待办或交付时，桌上堆起文件，纸片飘落。打开办公桌即可清除提醒。在输入框上方点「现在开会」，输入 `@` 可选择成员或全体。手机上展开「成员」即可看到这两个入口。

### 0.2.13 更新 · 会议、档案室与项目看板

在老板模式里，点「现在开会」可以讨论、表决，并把纪要存入终端档案室。在「老板办公桌 → 项目看板」征集认领，确认派工，跟进验收或交给其他员工。打开「经营报表」可查看验收结果、已上报的 Token 和终端忙碌时间。常用档案的摘录会进入对应终端和项目的模型上下文。私有交接和带常用档案的对话对访客隐藏。[查看图文操作指南](docs/office-mode.zh-CN.md#从开会到交付)。

![会议纪要与表决、项目看板待验收栏和经营报表](docs/screenshots/boss-operations-zh-CN.png)

### 老板办公桌和工作范围

打开「Agent 小队 → 新建协作 → 老板模式」。在群聊里安排工作，点顶部的**老板办公桌**查看自己所有办公室的审批、招聘申请和交付。手机上可以点顶部的小办公桌，也可以先展开「成员」。团队模板现在归入**精英团队**，已有模板、角色版本和工作记录继续可用。

![手机上的老板办公桌、逐项验收和工作简报](docs/screenshots/boss-desk-zh-CN.png)

**试着交办一份周报**。在「设置 → 配置设备池」给终端添加「构建机」「Windows」或自定义机房标签。在输入框上方打开「工作范围」，确认将使用的终端和关联项目。大项目留在原机，日志、截图等小文件可通过「附件」添加，每条最多 4 个，合计 8 MiB。

> 请根据项目记录起草本周周报，对照发布日志核实发布次数和修复数量。

1. **让秘书安排分工。** 不点名时，总经理秘书优先参考精英团队。缺少合适的员工时，秘书可提出招聘建议，由你确认。在其他机器工作的同一岗位可以另聘，原会话保留在原机。
2. **核对工作范围。** 指定终端和项目后，`@全体`、秘书派单和员工互相请教都限定在这里。点错人会提示改派或招聘。只写机器名无法锁定执行位置。
3. **验收交付。** 发消息前用「验收」写下检查项。员工交付后，打开「等你拍板」逐项确认，或把未通过的要求退回原作者。点「交付柜」搜索成果，点「工作简报」查看忙闲和排队情况。

![总经理秘书在指定范围内建议招聘写作和事实核查员工](docs/screenshots/hiring-zh-CN.png)

想先审计划、设依赖或安排人工确认，选择**预定流程模式**。两种模式均支持外包和只读参观。新建房间默认在外包区显示名称、人数和活动状态，参观默认关闭。未指定范围时，`@全体` 包含在场的外包员工，发送前请核对提示。倒计时最长 3 天，可单独关闭。「急停」请求中断正在执行的工作并取消排队消息。

[单 Agent 模式与连接库](docs/collaboration-connections.zh-CN.md)

[老板模式与外包区图文指南](docs/office-mode.zh-CN.md) · [下载离线镜像与校验文件](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.20)

### 把一次好用的分工留给下一次

![协调员、写作和评审一起准备试玩说明](docs/screenshots/pixel-office.png)

比如每次发布都要写玩家公告。你可以让写作角色先起草，把 QA 评审设为后续任务，再加一个人工确认步骤。调整每个角色的职责提示词，把成员、顺序和依赖一起保存成精英团队。下次发布只需选中它，填上新的工作目标。遇到分工之外的问题，还可以允许协调员增补专业角色。

角色和小队都支持导入、导出 JSON。你可以给评审角色创建新版提示词，也可以在编辑器里修改流程，或导入更新后的定义。已启动的协作有自己的角色和流程快照，方便回看当时采用的分工。

**欢迎把好用的角色脚本贡献回来。** 在角色目录中选定一个版本，导出 JSON，重新导入试用后，把文件放进自己 Fork 的 `community/roles/` 目录并提交 PR。介绍一下它用在哪个任务、预期交付什么。可参考[发布说明评审角色](community/roles/release-notes-reviewer.json)。

在「精英团队」里预览、创建或编辑团队模板。预定流程模式可以在工作目标下方指定精英团队。老板模式由秘书参考模板，实际派单只用本轮在场的内部员工。

### 查找角色与审核流程

在「Agent 小队 → 设置」中，可按名字或职责搜索角色，也能用成员或流程步骤搜索小队。收藏会置顶，隐藏后可从「已隐藏」恢复。偏好随账号保存。老板模式会优先列出收藏的模板供秘书参考，并跳过隐藏的团队和隐藏的招聘候选人。编辑这些偏好不会解雇在岗员工或改写已保存的协作。

| 新增小队 | 分工和交付 |
| --- | --- |
| 缺陷修复与回归 | 复现、修复、复测。未通过时最多返工两次，仍有问题则报告剩余风险。 |
| Web 功能交付 | 交互和后端并行，前端集成，测试覆盖手机和桌面路径。 |
| 调研与事实核查 | 事实核查员独立核对资料和争议主张，再由作者修订。 |
| 数据清洗与核对 | 数据工程师在副本上清洗，测试和数据分析分别验证重跑结果和总数。 |

手机端可按编号阅读流程、依赖和验收要求。发布、故障恢复、离职权限回收和采购付款材料准备新增人工确认。新选择的内置小队使用这些设置，原有协作保留启动时的流程。

![手机上的流程步骤、依赖和返工判定](docs/screenshots/mobile-workflow-zh-CN.png)

### 从社区导入，也把自己的模板分享出去

打开角色目录或精英团队，选择**从社区导入**，预览 GitHub 上的角色提示词或流程，导入后保存为自己的版本。预览和保存后的本地副本都以贡献者的 GitHub 账号署名，例如 `@octocat`。浏览和导入无需 GitHub 账号。浏览器需要能访问 api.github.com，内网也可以导入已下载的 JSON。

可以试试[会议决策与行动项交接](community/teams/meeting-handoff.json)，确认责任人和期限后生成跟进清单。也可以用[提案双人独立评审](community/teams/proposal-review.json)，让两个角色分别分析关键假设和成本，再合并成决策备忘录。社区目录支持按文件名搜索，导入前可检查提示词、流程和原始 JSON。分享时会省略本部署的模型选择，请在公开前检查名称、职责和步骤里是否含有内部信息。

![从公开社区目录预览并导入角色](docs/screenshots/community-import-zh-CN.png)

在自己编写的角色版本旁或自己创建的小队中选择**分享到 GitHub**。核对即将公开的内容，然后提交预填的 GitHub 议题。较长的模板可以从分享面板复制 JSON 粘贴到正文。GitHub 会把符合格式的提交写进[共享模板目录](community)。首次使用者可以从面板进入 GitHub 注册；超过 GitHub 议题长度限制的模板可通过 PR 贡献。

### 可以做什么

- **继续会话。** 选择电脑和项目，打开已有会话，发送附件，下载会话生成的文件。
- **组织小队。** 28 支内置精英团队涵盖游戏本地化、版本发布、招聘面试和财务月结等工作。每个模板都有角色、步骤和依赖关系，也可以让协调员自动选人。
- **查看进度。** 先审核草案，再查看任务依赖和工位会话。完成后可以阅读汇总、下载交付物。
- **自定义角色。** 从 55 个内置角色起步，保存自己的角色版本，分享小队模板。每个账号分别管理自己的设备、会话和审批，页面可随时切换中英文。

![角色库展示不同角色的职责和编辑入口](docs/screenshots/role-library-zh-CN.png)

### 本机体验

在 Linux AMD64 上首次安装，请先确认 [Docker Hub 镜像标签](https://hub.docker.com/r/xooooxx/agentteam/tags)中有 `0.2.20`。若标签不可用，可使用下方的离线镜像。升级前请先备份数据，并沿用原数据卷和配置。

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.2.20
```

**Docker Compose** 会从源码构建镜像，并将工作区保存在命名卷中。

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

打开 `http://127.0.0.1:8080`，输入用户名与至少 12 个字符的密码，点击“创建账号”。

**Docker 离线部署**适合不能直接拉取镜像的内网服务器。下载 Linux AMD64 镜像和校验文件，在下载目录运行以下命令。[镜像与校验文件](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.20)

```sh
sha256sum -c agentteam-0.2.20-linux-amd64.tar.sha256
docker load -i agentteam-0.2.20-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.2.20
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

### 绑定设备时选择助手或本地模型

Windows 支持桌面安装和兼容的原生 `codex.exe`。只有 CLI 时，脚本启动本机回环 app-server，跳过桌面快捷方式。登录恢复、联合快捷方式和后台检查使用隐藏窗口，粘贴绑定命令的 PowerShell 保持可见。若公司禁用了 Windows Script Host，请先确认能否使用自动恢复。

升级后如需更新本机脚本，请先保存工作，再复制新的修复命令到已绑定电脑执行，修复可能重启所选桌面。CLI 消息限 8000 个 UTF-8 字节。发送后网络中断时，请先核对原请求，避免重复执行。

打开「接入一台电脑」，可以直接选择 **Codex、Claude Code、Gemini CLI、Muse Code、Qwen3、DeepSeek-R1 或 GLM-4**。七种选项都通过目标电脑上的官方 Codex 执行器连接。使用 Claude、Gemini 或 Muse 时，先在目标电脑安装对应的 CLI 并登录。可以在高级设置里指定项目目录。留空时，设备上线后会自动使用执行器上报的启动目录。最后复制绑定页生成的 Windows PowerShell 或 Linux/macOS 命令，在目标电脑上执行。

![绑定设备页面上的七个选项，图中已选中 Qwen3](docs/screenshots/bind-assistant-zh-CN.png)

使用本地模型时，请在目标电脑安装并启动 Ollama，然后运行所选模型对应的命令。

| 模型 | 在目标电脑执行 |
| --- | --- |
| Qwen3 | `ollama pull qwen3:8b` |
| DeepSeek-R1 | `ollama pull deepseek-r1:8b` |
| GLM-4 | `ollama pull glm4:9b` |

绑定命令会检查所选模型是否可用。终端上线后，就可以向它提问，也可以为它分配小队中的文本任务。

设备绑定与修复命令会向管理员统计报告所选助手的检查结果，包括 CLI 缺失、版本检查失败、Ollama 服务不可达或模型检查失败。请在更新后重新复制命令。设备无法访问服务器时，可直接复制终端中的错误文字。

### 让内网电脑接入

官方 Codex 直接连接另一台电脑时要求使用 HTTPS。本机回环地址也支持 HTTP。

| 你的部署环境 | Docker 参数怎么填 |
| --- | --- |
| 已有 HTTPS 域名，设备已经信任它的证书 | 保持默认 `AGENTTEAM_BUILTIN_HTTPS=false`。填写 `AGENTTEAM_ENDPOINT=https://team.example.com`，用原有反向代理将全部路径、WebSocket 和流式响应转发到 8080 端口。 |
| 只有内网 IP，希望用 HTTPS 直接绑定 | 打开 `AGENTTEAM_BUILTIN_HTTPS=true`，填写 `AGENTTEAM_HTTPS_HOST=192.168.1.10`，将示例 IP 换成 Docker 服务器的内网 IP，并映射 8443 端口。 |

1. **启动容器。** 使用 Compose 时，将上表中的参数填入项目的 `.env`，执行 `docker compose up -d --build`。只有内网 IP 时也可以复制下面的 Docker Run 命令。

```sh
docker run -d --name agentteam --restart unless-stopped -p 8443:8443 -e AGENTTEAM_BUILTIN_HTTPS=true -e AGENTTEAM_HTTPS_HOST=192.168.1.10 -v agentteam-data:/data xooooxx/agentteam:0.2.20
```

2. **打开管理网页。** 已有受信任域名时，直接打开域名。使用内建 HTTPS 时，在 Docker 服务器执行下面的命令，把打印出的命令复制到打开网页的电脑上，用 PowerShell 执行。Mac 或 Linux 将末尾的 `windows` 换成 `macos` 或 `linux`。命令会将本次部署的根证书加入浏览器电脑的用户或系统信任库。随后打开 `https://192.168.1.10:8443`。使用 Compose 时改用 `docker compose exec -T agentteam agentteam-entrypoint browser-trust windows`。如果单位管理的浏览器使用单独的信任库，可用 `docker cp agentteam:/data/caddy/pki/authorities/local/root.crt ./agentteam-root.crt` 导出公开根证书并导入浏览器。

```sh
docker exec agentteam agentteam-entrypoint browser-trust windows
```

3. **绑定设备。** 在网页选择「添加设备」，复制对应系统的命令，到运行 Codex 的电脑上粘贴执行。开启内建 HTTPS 时，命令自带公开根证书，自动为执行器配置信任。「修复连接」命令也会刷新证书。设备列表显示「在线」即已完成。升级容器时，沿用原数据卷。

**家里只用一台电脑。** 如果 AgentTeam、浏览器和 Codex 都在同一台电脑上，按上面的命令启动容器，打开 `http://127.0.0.1:8080` 即可，无需域名、证书或反向代理。首次使用时，在网页添加终端，再以平时使用 Codex 的系统账号运行绑定命令。支持 Codex 命令行。Linux/macOS 仅使用 CLI 时，需在同一用户和 Codex 配置目录下保持 `codex app-server --listen unix://` 运行。

**手机或电脑通过家庭 Wi-Fi 打开网页。** 网页支持 HTTP 和 HTTPS。在可信内网使用 HTTP 时，在 `compose.yaml` 旁的 `.env` 写入以下配置，把示例 IP 换成服务器的内网 IP，执行 `docker compose up -d --build`。随后在手机或电脑打开 `http://192.168.1.10:8080`。HTTP 会明文传输登录密码和会话 Cookie，共享或不受信任的网络建议使用 HTTPS。

```dotenv
AGENTTEAM_BIND_IP=0.0.0.0
AGENTTEAM_ENDPOINT=http://192.168.1.10:8080
AGENTTEAM_EXECUTOR_ORIGIN=http://127.0.0.1:8080
```

#### 只有 HTTP 时，怎样接入 Codex？

先看 **Codex 装在哪台电脑**。打开网页的手机或电脑可以是另一台设备。

| 使用场景 | 操作 |
| --- | --- |
| Codex 和 Docker 在同一台电脑 | 在这台电脑打开 `http://127.0.0.1:8080`，选择「接入新终端」，复制并运行绑定命令。网页使用内网 IP 时，把执行器地址设为这个回环地址即可。 |
| Codex 在另一台电脑，只有内网 HTTP 地址 | 使用下方的本机连接助手。它复用网页端口，并为这次部署单独验证证书。 |
| Codex 电脑可以通过 SSH 登录 Docker 主机 | 设置 `AGENTTEAM_EXECUTOR_ORIGIN=http://127.0.0.1:8080`。在 Codex 电脑运行 `ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:8080:127.0.0.1:8080 user@192.168.1.10`，替换登录账号和主机地址，核对主机指纹并保持 SSH 运行，再在这台电脑执行绑定命令。 |
| 有多台电脑，希望都用命令直接绑定 | 打开 `AGENTTEAM_BUILTIN_HTTPS`，按上方步骤信任部署证书。 |
| 已有 HTTPS 域名，反代到容器时用 HTTP | 将执行器地址设为 Codex 电脑能够访问且信任的 HTTPS 地址。反代同时转发 WebSocket 升级请求即可。 |

**使用本机连接助手。** 请使用 AgentTeam 0.2.4 或更新版本的镜像，并把 HTTP 端口映射到局域网。Compose 可设置 `AGENTTEAM_BIND_IP=0.0.0.0`。在 Docker 主机上导出助手与本部署的公钥证书。下例适用于 Windows x64，容器名为 `agentteam`。Compose 用户也可以逐条使用 `docker compose cp agentteam:/… .`。

```sh
docker cp agentteam:/opt/connect/connect-windows-amd64.exe .
docker cp agentteam:/data/connect-root.pem .
```

通过可信渠道（例如 U 盘）将两个文件一起复制到 **运行 Codex 的电脑**。运行助手，输入 Docker 地址（例如 `http://192.168.1.10:8080`），打开助手显示的本机网页，登录后选择「接入新终端」，并在这台电脑执行生成的命令。使用期间保持助手运行。修复连接也从同一本机网页操作。重启助手时使用原来的本机端口。端口被占用时，可以用 `-port` 指定空闲端口，再通过新的本机地址重新生成绑定命令。

绑定页面可选择 Windows、macOS 或 Linux 的 x64 和 ARM64 版本。macOS 和 Linux 请先给文件执行权限，例如依次运行 `chmod +x connect-darwin-arm64` 和 `./connect-darwin-arm64`。助手在每次连接时验证服务端证书，网页和执行器通信都经过 TLS 加密。证书只需放在助手旁边。备份部署数据卷即可保留原来的服务身份。

注册默认向能访问此服务的人开放。可通过内网或反向代理限定访问范围。备份时停服并备份整个数据卷，包括里面的密钥。一个数据卷供一个服务实例使用。

### 认识更多智能体协作项目

如果你喜欢在像素办公室里安排分工，也可以看看这三个项目怎样处理角色、流程和编程任务。

- 想用代码给智能体分配角色、组织小队，可以看看 [CrewAI](https://github.com/crewAIInc/crewAI)。
- 想让工作流暂停等待人工决定，再从保存的状态继续，可以看看 [LangGraph](https://github.com/langchain-ai/langgraph)。
- 对能动手完成软件开发任务的编程智能体感兴趣，可以看看 [OpenHands](https://github.com/OpenHands/OpenHands)。

如果更喜欢用一句话把工作交给助手，可以用腾讯的 [Marvis（马维斯）](https://marvis.qq.com/) 远程处理电脑上的文件，用 [Grok Bot](https://x.ai/news/introducing-grok-bot) 发消息委派任务，在云电脑上与 Meta 的 [Muse](https://muse.ai/) 一起工作，或在 Slack 讨论串中跟进 [Orca Bot](https://orca.dev/changelog) 的编程任务。

### 一起改进

欢迎通过 [Issues](https://github.com/xO-ox-ai/AgentTeam/issues) 提交问题或建议新的精英团队。要提交修改，可 Fork 仓库，在分支上开发后发起 Pull Request。提交前运行 `go test ./...` 和 `go vet ./...`。将 `AGENTTEAM_CODEX_EXE` 设为兼容的官方 Codex 可执行文件路径，可运行使用隔离配置目录和本地模型测试服务的 `TestOfficialExecutorEndToEnd`。

[MIT License](LICENSE) · [Docker Hub](https://hub.docker.com/r/xooooxx/agentteam)
