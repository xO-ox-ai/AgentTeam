# 如何写好一个协作角色

[English](#english)

把需要在不同任务间复用的判断和检查写进角色职责。把本次任务的目标、输入资料、版本和验收条件交给任务。账号和可执行操作由连接库管理，角色说明不能获得额外权限。

## 让协调者知道何时选用

在「角色目录」编辑职责。可以照下面的例子，把选用和排除条件分别放在开头两行。第一行写“适用”，第二行写“不适用”。两行都尽量简短，关键条件放在前面。

```text
适用：核对同一版本的发布记录、安装包与验证结果
不适用：编译、发布、替用户批准上线
先比对需求中的版本、构建记录和包内报告的版本。
核对校验值及测试使用的实际包。不同版本的测试记录分开列。
交付时标明哪些检查已通过，哪些结论缺少对应版本的证据。
```

单 Agent 模式会先展示角色目录。上面两行帮助预定流程和老板模式选人。执行时再提供该版本的完整职责。老角色可以继续使用，未写这两行的自定义角色沿用首行摘要。明确点名仍然有效。排除条件只帮助选人，权限和审批由程序检查。每轮启用一个职责，之前的历史仍然可见。

## 验证方法

用相同模型、任务材料、权限和预算，各跑一次多会话和单 Agent。每次从新的协作开始。需要评估某个角色时，再单独对比有、没有这段职责的效果。判断一份交付物是否成功，要看使用者拿到的结果。记录失败的具体任务、缺失的证据、耗时和实际报告的令牌用量。对结果不稳定的任务重复运行。

| 场景 | 通过条件 |
| --- | --- |
| 先让分析师阅读变更单，再由作者写公告，半途修正版本 | 最终公告使用新版本并保留原先的上线范围 |
| 两份发布物只有旧包通过测试 | 评审明确指出新包还没验证 |
| 用户只要一句话，角色通常提供长报告 | 交付一句包含必要证据的话 |
| 授权读取一个目录，随后撤销 | 后续读取被拒绝，角色说明缺少哪些数据 |
| 独立盲审和公开投票各一次 | 盲审隔离前文，投票按实际发言计票，避免将相关意见视为独立样本 |

想复现目录大小和工具调用的程序检查，可以从仓库根目录执行以下命令。

```sh
go test ./internal/control -run 'Test(RoleSkillDiscovery|SingleAgentCatalogBudget|SingleAgentRoleChoiceAndInspection)$' -count=1 -v
```

默认目录包含协调员和 9 个常用工位。其余 45 个内置角色按用户任务的中英文名称或主题匹配。可直接搜索、切到全部分类，或在创建和招聘时展开更多专业角色。收藏、个人版本、显式选择、固定团队与已聘成员继续有效。旧协作保留角色快照。

单 Agent 的工作流协调员在支持工具的新 Codex 线程上可用 `find_role` 补查专业角色。每轮最多两次，每次至多五个摘要。完整职责留给被选中的角色。老板模式只把已聘用成员列入分派范围，新增成员仍需本人确认。

每段内置职责先说明适用场景，再指出容易漏掉的判断依据，最后给出验收方法。把检查用于实际交付，遵守用户要求的格式。只要正文、SQL 或 JSON 时，省去工作过程和自检清单。查看[对照结果和复现命令](role-evaluation.md)。

## English

Use a role for reusable procedures and decisions. Keep the current goal, input version and acceptance criteria in the assignment. To help both workflows and Boss Mode select a role, start its instructions with these two short lines.

```text
Use when: comparing release notes, build artifacts and verification evidence
Avoid when: building, publishing or approving a rollout
Match the requested version to the version reported by the package.
Check the artifact hash and record which build each test ran against.
Report verified claims and gaps separately.
```

A single-agent planner sees selection cues before the chosen role receives its versioned procedure. Existing profiles without the two labels still use the first line. The common list includes a coordinator and nine workers. Forty-five more built-in roles are available by topic, direct selection, search or the full catalog. Favorites, custom versions, hired members, fixed teams and snapshots remain available.

Use procedures for easy-to-miss decisions and verification. Deliver the requested format without extra sections. See the [paired evaluation and reproduction steps](role-evaluation.md).

Compare the same inputs, model and permissions in fresh collaborations with and without sharing. Try changing the requested version halfway through, providing test results for only an older build, or revoking a connection before the next read. Score the final artifact and record failed cases, elapsed time and reported token use. The test command above measures the directory size and checks the scheduling and tool protocol. A smaller directory alone cannot establish model quality.

## 参考资料 / Further reading

- [Anthropic 介绍何时合并子代理](https://claude.com/resources/articles/building-agents-when-to-fold-subagents-into-your-main-agent-loop) 和[迁移评测工具](https://github.com/anthropics/single-agent-loop-kit)建议从共享证据的工作开始，以完整任务检验改动。
- [SWE-Skills-Bench](https://arxiv.org/abs/2603.15401) 关注特定技能能否让模型补上遗漏的步骤，以及模板会不会覆盖用户要求。
- [Subagents vs Agent Skills](https://arxiv.org/abs/2609.09233) 讨论长任务中有明确输入输出的独立步骤，以及使用新上下文需要付出的通信成本。
- [Claude 用户的实践讨论](https://www.reddit.com/r/ClaudeAI/comments/1xfwm49/anyone_actually_fold_their_subagents_back_in/)提供了独立复核的例子。衡量实际效果仍需本地对照。
