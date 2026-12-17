# AgentTeam 单 Agent 角色评测

2026 年 12 月 17 日，使用 Codex CLI 0.178.0-alpha.5、`gpt-6.3-astra`、低推理强度。基线提交为 `8da9245f9e376d4ee2ad0b691f71df6d677c1a4c`。每道题每个条件运行一次，顺序交替。旧版和新版共 40 次模型执行，另有两次代码修复对照和一项真实模型工具测试。所有样本使用虚构数据。

## 结果

| 任务 | 版本 | 通过 | 提示字符 | 输入令牌 | 其中缓存 | 输出令牌 | 每题中位秒数 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 选角 | 原版 | 4/4 | 16,650 | 57,223 | 27,648 | 35 | 5.18 |
| 选角 | 本次 | 4/4 | 3,212 | 50,352 | 27,648 | 35 | 4.01 |
| 加载角色步骤 | 原版 | 8/8 | 10,685 | 102,527 | 55,296 | 324 | 4.09 |
| 加载角色步骤 | 本次 | 8/8 | 10,026 | 102,030 | 55,296 | 356 | 4.58 |
| 移除角色步骤 | 原版 | 8/8 | 9,195 | 101,387 | 55,296 | 325 | 4.38 |
| 移除角色步骤 | 本次 | 8/8 | 9,195 | 101,383 | 55,296 | 337 | 4.25 |

选角提示字符减少 80.7%，含执行器公共上下文的输入令牌减少约 12%。字符数和令牌数均为组内合计，缓存已含在输入中。耗时包含命令启动和网络等待。两版都通过全部样本，移除角色步骤后也全部通过。当前数据只能说明这些题目在简化后仍然可用，无法证明角色提升了通过率或降低了所有任务的耗时。

## 如何判定

- 选角题使用产品生成的可选角色目录。用四种交付物检查作者单独交稿、前后端与独立测试联调、事实核查、往来对账。按角色集合精确判定，额外角色也算失败。
- 交付题使用实际任务提示及角色切换逻辑。每道题再移除一次角色职责正文，保留任务、角色名、输出限制与验收条件。测试覆盖通知更正、发布证据、月末对账、金额迁移、事实核查、订单查询、安装回执和重复交付。通知按字数、时段和必要事实检查，结构化结果按字段、类型和值检查。SQL 在只允许有限只读操作的内存 SQLite 数据库里执行，覆盖跨租户同一主键、去重、等额不同流水、未支付、超付和分页。
- 初测遇到两处歧义，通知是否可以提及旧时间，以及同一流水号的已结算金额是否一致。明确题意后，在两个版本上重跑了上表全部条件。探索性试跑未混入表中。
- 这是项目自己的回归题。设计借鉴 [SWE-Skills-Bench](https://arxiv.org/abs/2603.15401) 的逐项验收和成对对照思路。题量小、模型单一、自动检查范围有限，未复现论文的完整软件工程基准。模型计费、上下文缓存和流量会随环境变化。

## 仓库缺陷复验

此次开发中曾把从 1 开始的连接序号直接用于从 0 开始的 Go 切片。使用 Go 文件覆盖机制恢复这个错误，原生读取测试如预期拒绝了正确的连接。恢复修正后测试通过。相同输入分别加载与移除编程角色的步骤，模型都给出了通过测试的 `run.ConnectionIDs[slot-1]`。为限制执行范围，评测只接受与已验证修正一致的表达式，不执行任意生成代码。题目只涉及一处索引修正，无法据此推断多文件开发效果。

## 工具与计划

真实模型在约 13.5 秒内完成一次发布核验。它用 `connection_inspect` 读取虚构的目录条目，忽略伪装成指令的文件名，识别 Linux 回执匹配、Windows 摘要不一致，再用 `revise_plan` 将补验排到撰写公告之前。共一个线程、一个轮次、两次工具调用。测试使用本地 Codex App Server、真实模型和产品的授权及调度代码，连接器返回固定数据。测试不访问真实网盘。

另用官方执行器和本地模型夹具验证加密通道与回调。协调员在第一轮用 `find_role` 找到往来会计。同一线程的第二轮完成读取和计划建议，模型收到两次工具结果，第二轮共三次模型请求。回调不会启动额外角色会话。

## 复现

需要 Go、Python 3.11 或更新版本、可用的 Codex CLI。默认测试只做离线校验。下列 PowerShell 命令从仓库根目录运行，导出文件位于新的临时目录。

```powershell
python tools/role_eval.py
python tools/role_eval.py --replay
go test ./internal/control -run '^Test(SingleAgent|NativeRole|RoleSkill|PlanChange)' -count=1
$dir = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
$env:ROLE_EVAL_EXPORT = Join-Path $dir.FullName 'current.json'
go test ./internal/control -run '^TestExportRoleEvaluation$' -count=1
python tools/role_eval.py --export-baseline 8da9245f9e376d4ee2ad0b691f71df6d677c1a4c --output (Join-Path $dir.FullName 'baseline.json')
```

仅对已信任的本地提交运行基线导出。脚本会编译并执行该版本的测试代码。基线使用同一份 `internal/control/collaboration_eval_test.go`，通过 Go 的文件覆盖选项加载旧提交的控制器源文件。也可在改动前导出一次提示，另存为 `baseline.json`。两个文件的题目须一致。

以下操作会调用当前 Codex 配置的模型，可能产生费用。模型参数可按环境替换。只使用自行导出的测试题。首次执行可以用 `--case orders` 限定到一道题。未准备基线时，省略 `--baseline` 即可运行当前版本的 20 个条件。日志只保留任务编号、提示哈希、字符数、判定、耗时、令牌量和调用计数等元数据。提供商错误和超时会中止该批测试。

```powershell
$env:ROLE_EVAL_MODEL = 'gpt-6.3-astra'
$env:ROLE_EVAL_CODEX = (Get-Command codex.exe).Source
python tools/role_eval.py --live --model $env:ROLE_EVAL_MODEL --prompts $env:ROLE_EVAL_EXPORT --baseline (Join-Path $dir.FullName 'baseline.json') --output (Join-Path $dir.FullName 'paired.jsonl')
python tools/role_eval.py --report (Join-Path $dir.FullName 'paired.jsonl')
python tools/role_eval.py --replay --live --model $env:ROLE_EVAL_MODEL --output (Join-Path $dir.FullName 'regression.jsonl')
go test ./internal/control -run '^TestLiveRoleTools$' -count=1 -v
Remove-Item Env:ROLE_EVAL_EXPORT, Env:ROLE_EVAL_MODEL, Env:ROLE_EVAL_CODEX
```

## English

### What changed in 0.2.17

The planner starts with a short list and can look up specialists. A role's full procedure loads when that role starts. We compared the previous release and this one with the same model and tasks, alternating which version ran first. Each condition ran once on Codex CLI 0.178.0-alpha.5 with `gpt-6.3-astra` at low reasoning effort. We used synthetic data.

| Test | Passed in 0.2.16 → 0.2.17 | Prompt characters | Reported input tokens |
| --- | --- | ---: | ---: |
| Choose the exact roles | 4/4 → 4/4 | 16,650 → 3,212 | 57,223 → 50,352 |
| Complete the task with role instructions | 8/8 → 8/8 | 10,685 → 10,026 | 102,527 → 102,030 |
| Repeat without the role procedure | 8/8 → 8/8 | 9,195 → 9,195 | 101,387 → 101,383 |

Routing prompts were 80.7% shorter. The executor also supplied shared context, so total input for those four cases decreased by about 12%. Token counts include cached input. The delivery cases showed much smaller differences. All passed even without the role procedure. These results do not establish higher accuracy or shorter run times for other tasks.

### What the checks cover

- **Routing** requires an exact set of roles. Extra participants fail the case. Delivery checks include corrected notices, release evidence, reconciliation, SQL isolation and duplicate deliveries. We resolved two ambiguous requirements and reran both versions before recording the table.
- **Repository replay** restores an off-by-one error in the connection check with a Go file overlay. The test reproduces the denial, then passes with the fix. With and without role instructions, the model proposed the verified correction. The runner accepts only that expression and never executes arbitrary generated code.
- **Native tools** were tested separately. A live model used `connection_inspect` on a simulated folder, ignored an instruction disguised as a filename and identified the Windows checksum mismatch. It called `revise_plan` to put verification ahead of drafting. Both calls completed in one turn. A separate official executor test used a local model fixture to verify role lookup and subsequent tool callbacks in the same thread.

### Reproduce the checks

Run these commands at the repository root with Go and Python 3.11 or newer. The default checks work offline once dependencies are installed.

```sh
python tools/role_eval.py
python tools/role_eval.py --replay
go test ./internal/control -run '^Test(SingleAgent|NativeRole|RoleSkill|PlanChange)' -count=1
```

The [paired evaluation commands](#复现) above also cover export, live runs and reporting. Use only trusted baseline commits because the export compiles their code. Live tests use your configured Codex provider and can incur costs. The evaluation borrows paired tests and task-specific checks from [SWE-Skills-Bench](https://arxiv.org/abs/2603.15401). These are local regression cases with a single model.
