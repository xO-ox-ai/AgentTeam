package control

import "fmt"

// The order here is the order of the built-in section in the team picker.
var teamPresets = []struct {
	id, name string
	tasks    []collaborationTaskSpec
}{
	{"bugfix", "缺陷修复与回归", []collaborationTaskSpec{
		presetTask("reproduce", "tester", "用最小样例复现，记录版本、输入和预期结果"),
		presetTask("patch", "program", "定位原因，修复并补充自动化回归用例", "reproduce"),
		presetTask("verify", "tester", "复测原始样例并检查相邻路径", "patch", "reproduce"),
		presetTask("repair", "program", "依据失败报告定向返工，更新同一份候选版本", "patch"),
		presetTask("review", "reviewer", "核对补丁、最终验证记录与剩余风险", "patch"),
	}},
	{"web-delivery", "Web 功能交付", []collaborationTaskSpec{
		presetTask("scope", "product", "明确页面使用者、关键路径与接口验收样例"),
		presetTask("design", "interaction", "画出桌面和手机状态，涵盖加载、空白与失败", "scope"),
		presetTask("api", "backend", "实现数据契约、权限判断与错误响应", "scope"),
		presetTask("ui", "frontend", "按设计接入接口，处理触控、键盘及错误恢复", "design", "api"),
		presetTask("test", "tester", "在窄屏和桌面验证主路径与异常恢复", "ui"),
	}},
	{"evidence-brief", "调研与事实核查", []collaborationTaskSpec{
		presetTask("sources", "analyst", "界定问题与时间范围，归集原始来源和不同观点"),
		presetTask("draft", "writer", "起草带出处的简报，区分事实与判断", "sources"),
		presetTask("verify", "fact-checker", "逐项核查引用、数字口径和证据缺口", "sources", "draft"),
		presetTask("final", "writer", "修订存疑表述，交付含来源和限制的最终稿", "draft", "verify"),
	}},
	{"data-quality", "数据清洗与核对", []collaborationTaskSpec{
		presetTask("contract", "data-analysis", "约定数据粒度、字段口径和核对总数"),
		presetTask("transform", "data-engineer", "在副本上清洗，交付可重跑脚本和异常记录", "contract"),
		presetTask("check", "tester", "验证重复执行、空值、异常数据和原始文件完整性", "transform"),
		presetTask("reconcile", "data-analysis", "独立复算总数，解释差异并标出不可用的范围", "contract", "transform"),
		presetTask("handoff", "collaborator", "交付数据字典、验证记录和差异清单", "check", "reconcile"),
	}},
	{"prototype", "玩法原型", []collaborationTaskSpec{
		presetTask("brief", "gameplay", "明确玩法假设和可观察的试玩目标"),
		presetTask("flow", "interaction", "设计操作流与反馈草图", "brief"),
		presetTask("build", "program", "用占位素材实现可玩循环", "flow"),
		presetTask("play", "research", "记录试玩行为并给出迭代或立项建议", "build"),
	}},
	{"feature", "功能研发", []collaborationTaskSpec{
		presetTask("scope", "product", "确认玩家需求与验收场景"),
		presetTask("rules", "system-design", "定稿规则、接口与异常样例", "scope"),
		presetTask("client", "game-client", "实现客户端交互", "rules"),
		presetTask("server", "backend", "实现服务端规则与数据接口", "rules"),
		presetTask("verify", "tester", "联调并按样例回归两个实现", "client", "server"),
	}},
	{"character", "角色美术", []collaborationTaskSpec{
		presetTask("brief", "art-director", "明确角色定位、风格与机型预算"),
		presetTask("concept", "art", "定稿剪影、三视图与配色", "brief"),
		presetTask("model", "character-art", "制作模型、材质与贴图", "concept"),
		presetTask("rig", "animation", "完成绑定、动作与导出", "model"),
		presetTask("preview", "tech-art", "在引擎中验收动作表现和性能", "rig"),
	}},
	{"event", "活动运营", []collaborationTaskSpec{
		presetTask("goal", "live-ops", "明确活动人群、指标和档期"),
		presetTask("rules", "planning", "编制活动规则、素材需求和配置", "goal"),
		presetTask("rewards", "economy", "测算奖励投放及极端领取情况", "rules"),
		presetTask("metrics", "data-analysis", "定义埋点和复盘指标", "goal"),
		presetTask("rehearse", "tester", "预演开放、重复领取与关闭场景", "rewards", "metrics"),
		presetTask("report", "live-ops", "汇总上线安排、实际指标和复盘结论", "rehearse"),
	}},
	{"onboarding", "新人入职", []collaborationTaskSpec{
		presetTask("intake", "hr", "确认到岗日期与岗位"),
		presetTask("needs", "manager", "列出首日工作、工具与权限需求", "intake"),
		presetTask("desk", "admin", "准备工位与领用记录", "needs"),
		presetTask("setup", "it", "核对设备、账号开通及首日登录条件", "needs"),
		presetTask("confirm", "hr", "汇总本人首日验证结果与待办", "desk", "setup"),
	}},
	{"procurement", "外包采购", []collaborationTaskSpec{
		presetTask("spec", "manager", "定义交付规格、里程碑及验收样例"),
		presetTask("quotes", "procurement", "按规格比选供应商与报价", "spec"),
		presetTask("terms", "legal", "审查授权、修改与验收条款", "quotes"),
		presetTask("budget", "accounting", "核对预算、税费和付款节点", "quotes"),
		presetTask("accept", "manager", "整理签约决定及实际交付验收凭据", "terms", "budget"),
		presetTask("payment", "accounting", "根据合同与验收凭据准备付款材料", "accept"),
	}},
	{"product-review", "产品需求评审", []collaborationTaskSpec{
		presetTask("problem", "product", "界定用户问题、场景与决策范围"),
		presetTask("evidence", "research", "核实反馈、样本与现有解决办法", "problem"),
		presetTask("options", "system-design", "比较方案并给出可观察的验收样例", "evidence"),
		presetTask("cost", "program", "估算技术代价、依赖与可行范围", "options"),
		presetTask("decision", "product", "汇总优先级、范围和待决事项", "cost"),
	}},
	{"economy", "数值与经济平衡", []collaborationTaskSpec{
		presetTask("rules", "system-design", "定义系统规则与资源流向"),
		presetTask("baseline", "data-analysis", "核对玩家分层及经济基线", "rules"),
		presetTask("model", "economy", "模拟分层成长和极端资源路径", "baseline"),
		presetTask("verify", "tester", "验证参数边界与复算样例", "model"),
	}},
	{"audio", "音乐与游戏音频", []collaborationTaskSpec{
		presetTask("brief", "audio-director", "确认游戏状态、配乐方向与交付规格"),
		presetTask("score", "music", "制作配乐样曲、分轨及循环段", "brief"),
		presetTask("effects", "audio-design", "制作音效与事件映射表", "brief"),
		presetTask("integrate", "audio-tech", "接入音频并实测进战、胜利与探索切换", "score", "effects"),
	}},
	{"trailer", "宣传视频", []collaborationTaskSpec{
		presetTask("brief", "producer", "明确渠道、受众、时长和导出规格"),
		presetTask("boards", "director", "交付脚本、镜头表与动态分镜", "brief"),
		presetTask("cut", "video", "录制游戏素材并交付锁定画面的剪辑版", "boards"),
		presetTask("mix", "audio-design", "按锁定画面完成配音与混音", "cut"),
		presetTask("export", "video", "合成声音字幕并检查多画幅成片", "mix", "cut"),
	}},
	{"release", "版本发布", []collaborationTaskSpec{
		presetTask("scope", "release-manager", "锁定候选构建号与变更范围"),
		presetTask("build", "program", "产出候选构建与可核验的变更清单", "scope"),
		presetTask("test", "tester", "回归候选版本并记录阻断项", "build"),
		presetTask("rollout", "service-ops", "核对分批发布和回退条件并汇总执行记录", "test"),
		presetTask("notice", "live-ops", "编制对应版本的玩家公告", "build"),
		presetTask("close", "release-manager", "核对上线指标、公告和发布记录", "rollout", "notice"),
	}},
	{"incident", "线上故障响应", []collaborationTaskSpec{
		presetTask("triage", "incident-lead", "判定影响并明确事故分工"),
		presetTask("diagnose", "backend", "定位异常模块与可验证的恢复办法", "triage"),
		presetTask("notice", "support", "根据已知影响准备玩家通告", "triage"),
		presetTask("restore", "service-ops", "执行获准的恢复操作并监测服务入口", "diagnose"),
		presetTask("verify", "tester", "验证受影响的玩家路径", "restore"),
		presetTask("review", "incident-lead", "汇总恢复时间线、沟通记录与改进责任人", "verify", "notice"),
	}},
	{"helpdesk", "IT 服务台", []collaborationTaskSpec{
		presetTask("ticket", "helpdesk", "记录报障入口、影响范围与时间线"),
		presetTask("diagnose", "it", "检查终端环境并定位问题", "ticket"),
		presetTask("fix", "service-ops", "核对变更方案、处理结果与回退办法", "diagnose"),
		presetTask("close", "helpdesk", "收集报障人复测结果并整理知识条目", "fix"),
	}},
	{"month-end", "财务月结", []collaborationTaskSpec{
		presetTask("period", "accounting", "核对期间、科目与关账范围"),
		presetTask("ledger", "payables", "对账渠道流水、费用与往来明细", "period"),
		presetTask("evidence", "business-finance", "核实差异对应的业务单据", "ledger"),
		presetTask("close", "finance-lead", "复核调整依据、月报与未清事项", "evidence", "ledger"),
	}},
	{"narrative", "分支剧情", []collaborationTaskSpec{
		presetTask("outline", "narrative", "设计角色动机、选择与结局"),
		presetTask("script", "writer", "编写分支对话和汇合段落", "outline"),
		presetTask("wire", "gameplay", "接入剧情条件、变量与触发点", "script"),
		presetTask("play", "tester", "回放关键选择路径并核对结局", "wire"),
	}},
	{"localization", "游戏本地化", []collaborationTaskSpec{
		presetTask("scope", "product", "汇总语言范围、界面截图与文本上下文"),
		presetTask("translate", "translator", "按术语表翻译并保留标签和占位符", "scope"),
		presetTask("review", "reviewer", "对照原文审校语义和角色口吻", "translate"),
		presetTask("integrate", "game-client", "导入审校译文并生成目标语言预览", "review"),
		presetTask("verify", "language-qa", "实机检查截断、字体、变量替换与地区格式", "integrate"),
	}},
	{"performance", "客户端性能优化", []collaborationTaskSpec{
		presetTask("baseline", "performance", "固定机型与场景并记录帧耗时基线"),
		presetTask("profile", "performance", "采样定位主要瓶颈与复测指标", "baseline"),
		presetTask("optimize", "game-client", "实施目标优化并交付候选版本", "profile"),
		presetTask("verify", "tester", "同场景对比耗时、内存与画面回归", "optimize", "baseline"),
	}},
	{"feedback", "玩家反馈分诊", []collaborationTaskSpec{
		presetTask("intake", "support", "按环境、版本与现象整理原始反馈"),
		presetTask("dedupe", "data-analysis", "聚合同类问题并标记影响范围", "intake"),
		presetTask("repro", "tester", "验证代表性样例并记录复现条件", "dedupe"),
		presetTask("assign", "product", "区分缺陷、需求与咨询并指定跟进人", "repro"),
		presetTask("reply", "support", "起草对应回复并记录回访条件", "assign"),
	}},
	{"level-design", "关卡白盒", []collaborationTaskSpec{
		presetTask("brief", "gameplay", "定义关卡体验与玩家通关目标"),
		presetTask("layout", "level", "搭建白盒、遭遇和检查点", "brief"),
		presetTask("play", "research", "试玩并记录迷路、卡关和耗时位置", "layout"),
		presetTask("revise", "level", "根据试玩证据调整路线并交付白盒版本", "play"),
	}},
	{"accessibility", "游戏无障碍体验", []collaborationTaskSpec{
		presetTask("scope", "interaction", "选定核心路径与可访问性验收场景"),
		presetTask("audit", "tester", "走查输入、字幕、对比度与反馈线索", "scope"),
		presetTask("fix", "game-client", "实现替代输入、显示或提示改进", "audit"),
		presetTask("verify", "interaction", "按原场景验证并记录仍受限的操作", "fix"),
	}},
	{"experiment", "运营实验分析", []collaborationTaskSpec{
		presetTask("hypothesis", "live-ops", "定义目标人群、实验假设和决策问题"),
		presetTask("design", "data-analysis", "确定分组、指标、观察窗口与停止条件", "hypothesis"),
		presetTask("track", "backend", "实现分组与事件记录", "design"),
		presetTask("validate", "tester", "验证互斥分组和埋点样本", "track"),
		presetTask("readout", "data-analysis", "分析实际样本与不确定性并给出建议", "validate"),
	}},
	{"hiring", "招聘面试", []collaborationTaskSpec{
		presetTask("brief", "manager", "明确岗位产出与能力要求"),
		presetTask("rubric", "hr", "制作岗位说明、统一题目与评分标准", "brief"),
		presetTask("interview", "manager", "汇总工作样例和面试证据并逐项评分", "rubric"),
		presetTask("decision", "hr", "整理评估分歧、录用决定待办与沟通稿", "interview"),
	}},
	{"offboarding", "员工离职交接", []collaborationTaskSpec{
		presetTask("scope", "hr", "确认生效时间、交接范围及责任人"),
		presetTask("handoff", "manager", "核对项目、文件和接手人", "scope"),
		presetTask("assets", "admin", "核对设备领用与归还凭据", "scope"),
		presetTask("access", "it", "按交接和授权时间核对账号与权限回收", "handoff"),
		presetTask("close", "hr", "汇总交接确认、资产差异和未结项", "assets", "access"),
	}},
	{"license", "素材授权审查", []collaborationTaskSpec{
		presetTask("inventory", "producer", "列出素材版本、来源、渠道和使用期限"),
		presetTask("rights", "legal", "逐项核对授权链、可用范围与补授条件", "inventory"),
		presetTask("replace", "art", "为受限素材准备可追溯的替换方案", "rights"),
		presetTask("record", "producer", "整理可用清单、署名要求与待授权项", "rights", "replace"),
	}},
}

// These checkpoints are part of the reusable graph, so copying a team,
// validating edits and resuming a run all use the same branch semantics.
var presetCheckpoints = map[string]struct {
	target string
	gate   collaborationGateSpec
}{
	"bugfix":      {target: "review", gate: collaborationGateSpec{ID: "regression", Title: "回归检查，失败时最多返工两次", Kind: "loop", SourceTaskID: "verify", RepairTaskID: "repair", MaxAttempts: 2}},
	"release":     {target: "rollout", gate: collaborationGateSpec{ID: "release-ready", Title: "核对候选版本、回归结果与回退条件，是否允许分批发布？", Kind: "decision", SourceTaskID: "test"}},
	"incident":    {target: "restore", gate: collaborationGateSpec{ID: "restore-approved", Title: "核对影响和回退办法，是否允许执行恢复方案？", Kind: "decision", SourceTaskID: "diagnose"}},
	"offboarding": {target: "access", gate: collaborationGateSpec{ID: "access-approved", Title: "核对交接人、账号范围和生效时间，是否允许继续？", Kind: "decision", SourceTaskID: "handoff"}},
	"procurement": {target: "payment", gate: collaborationGateSpec{ID: "payment-review", Title: "验收凭据是否齐全，可以准备付款材料吗？", Kind: "decision", SourceTaskID: "accept"}},
}

var presetCriteria = map[string]string{
	"bugfix.verify":         "原始失败样例在候选版本通过\n相邻路径及新增回归用例通过",
	"web-delivery.test":     "窄屏下无内容截断，操作按钮可达\n桌面键盘可完成关键流程\n失败后可重试且无重复提交",
	"evidence-brief.verify": "核心主张能追溯至明确出处\n数值、日期和适用范围一致",
	"data-quality.check":    "原始文件保持不变\n重复执行得到一致结果\n异常记录可追溯",
	"release.test":          "候选构建号和测试范围明确\n逐项记录通过、失败及未测内容\n给出阻断项和回退依据",
}

func presetTask(id, profileID, title string, dependencies ...string) collaborationTaskSpec {
	return collaborationTaskSpec{ID: id, ProfileID: profileID, Title: title, Dependencies: dependencies, ExecutionMode: collaborationModeWorkspace}
}

// Resolve the system version once at startup. User-created copies and runs
// persist their own snapshots, while the default catalog ships with the binary.
func (s *Store) loadBuiltinTeams() error {
	for _, preset := range teamPresets {
		team := &fixedTeam{Builtin: true, Author: "系统", ID: "builtin-" + preset.id, Name: preset.name, BaseName: preset.name, Revision: 1}
		seats := map[string]int{}
		plan := collaborationPlan{}
		checkpoint, gated := presetCheckpoints[preset.id]
		if gated {
			plan.Gates = []collaborationGateSpec{checkpoint.gate}
		}
		linked := false
		for _, task := range preset.tasks {
			id := task.ProfileID
			slot, exists := seats[id]
			if !exists {
				p, err := s.roleVersion("", id, roleReference{id, 1})
				if err != nil {
					return fmt.Errorf("built-in team %s, role %s: %w", preset.id, id, err)
				}
				slot = len(team.Members)
				seats[id] = slot
				team.Members = append(team.Members, teamMember{Profile: p})
			}
			team.Members[slot].Count++
			task.Role = team.Members[slot].Profile.Role
			task.Criteria = presetCriteria[preset.id+"."+task.ID]
			if gated && task.ID == checkpoint.target {
				task.GateDependencies = []collaborationGateDependency{{GateID: checkpoint.gate.ID, Outcome: "pass"}}
				linked = true
			}
			plan.Tasks = append(plan.Tasks, task)
		}
		if gated && !linked {
			return fmt.Errorf("built-in team %s has no task for checkpoint %s", preset.id, checkpoint.gate.ID)
		}
		graph, err := team.importWorkflow(&plan)
		if err != nil {
			return fmt.Errorf("built-in team %s: %w", preset.id, err)
		}
		team.Workflow = graph
		s.builtinTeams = append(s.builtinTeams, team)
	}
	return nil
}

func (s *Store) fixedTeamByID(id string) *fixedTeam {
	if team := s.data.FixedTeams[id]; team != nil {
		return team
	}
	for _, team := range s.builtinTeams {
		if id == team.ID {
			return team
		}
	}
	return nil
}
