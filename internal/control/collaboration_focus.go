package control

import (
	"slices"
	"strings"
)

// Specialist versions remain addressable. Match the user's words against a
// small bilingual index rather than advertising every procedure on each turn.
var roleTopics = map[string]string{
	"custom":           "通用工位|自定义工位|generalist",
	"fact-checker":     "核查|核对引用|事实性|查证|核实|fact check|verify claims|citations",
	"data-engineer":    "迁移|数据管道|字段映射|清洗|建表|数据源|etl|migration|schema|pipeline",
	"audio-director":   "音频风格|声音风格|听感|audio direction",
	"incident-lead":    "故障|事故|应急|宕机|incident|outage",
	"payables":         "收付|应收|应付|未清|往来账|对账|receivable|payable|reconciliation",
	"business-finance": "损益|盈亏|利润|经营分析|profit|margin|forecast",
	"gameplay":         "玩法|战斗机制|game mechanic",
	"system-design":    "养成系统|游戏系统|成长系统|game system",
	"game-client":      "游戏客户端|引擎|unity|unreal|godot|game client",
	"interaction":      "原型|交互|用户体验|prototype|usability|ux",
	"art-director":     "美术风格|视觉风格|art direction",
	"character-art":    "建模|角色美术|角色设计|character model|character design",
	"animation":        "动画|骨骼|绑定动作|rigging",
	"tech-art":         "着色器|渲染|材质|shader|rendering",
	"live-ops":         "运营活动|活动运营|live ops",
	"economy":          "游戏经济|掉落|数值|平衡性|balancing",
	"manager":          "业务决策|业务审批|business owner",
	"procurement":      "采购|询价|比价|招标|purchase|sourcing",
	"finance-lead":     "财务审核|财务审批|预算审批|financial approval",
	"research":         "用户调研|访谈|问卷|用户研究|survey|interview|user research",
	"audio-design":     "音效|声音设计|sound design|sfx",
	"audio-tech":       "音频接入|音频实现|音频引擎|wwise|fmod",
	"producer":         "排期|制片|制作统筹|production schedule",
	"director":         "分镜|脚本创作|分场|storyboard|screenplay",
	"video":            "视频|剪辑|短片|trailer",
	"release-manager":  "发布|发版|回滚|灰度|上线|打包|rollout|rollback|deploy|release",
	"service-ops":      "运维|部署|监控|停服|容器|kubernetes|docker|monitoring|sre",
	"support":          "客服|玩家沟通|客诉|工单回复|customer support",
	"helpdesk":         "服务台|设备报修|账号故障|service desk",
	"narrative":        "剧情|叙事|对白|台词|dialogue|storyline",
	"level":            "关卡|地图设计|level design",
	"translator":       "翻译|译文|本地化|多语言|translate|translation|localization",
	"language-qa":      "语言质量|译审|译文校对|lqa|linguistic qa",
	"performance":      "性能|延迟|卡顿|内存|帧率|latency|throughput|profiling",
	"program":          "代码|编程|修复缺陷|编译|coding|debug|code change|bug fix",
	"collaborator":     "交接稿|跨工位清单|版本对照|handoff inventory",
	"music":            "作曲|配乐|乐曲|音乐|soundtrack",
	"art":              "美术|插画|海报|原画|illustration|poster",
	"planning":         "活动方案|活动策划|活动规则|event planning",
	"accounting":       "账目|费用|核算|凭证|预算|发票|报表|accountant|budget|invoice",
	"hr":               "招聘|人事|岗位|离职|入职|面试|hiring|recruit|onboarding|offboarding",
	"admin":            "行政|场地|差旅|会务|办公用品|travel booking",
	"it":               "信息技术|电脑配置|设备回收|账号开通|it support",
	"legal":            "合同|条款|授权协议|法律|许可|版权|contract|license|licence|copyright",
}

func (p roleProfile) onDemand() bool {
	return roleTopics[p.ID] != "" && p.Author == "系统" && p.Version == 1 && p.CreatedAt.IsZero()
}

func topicMatches(text, term string) bool {
	word := func(b byte) bool {
		return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9' || b == '_'
	}
	for term != "" {
		before, after, ok := strings.Cut(text, term)
		if !ok {
			return false
		}
		if (before == "" || !word(term[0]) || !word(before[len(before)-1])) &&
			(after == "" || !word(term[len(term)-1]) || !word(after[0])) {
			return true
		}
		text = after
	}
	return false
}

func (p roleProfile) matchesTopic(text string) bool {
	if !p.onDemand() {
		return true
	}
	for _, term := range []string{p.ID, strings.ToLower(p.Name), specialistRoles[p.ID].name} {
		if p.ID == "it" && strings.EqualFold(term, "it") && strings.TrimSpace(text) != "it" {
			continue
		}
		if topicMatches(text, strings.ToLower(term)) {
			return true
		}
	}
	for _, term := range strings.Split(roleTopics[p.ID], "|") {
		if topicMatches(text, term) {
			return true
		}
	}
	return false
}

func (run *collaborationRun) roleTopic() string {
	text := strings.Join([]string{run.Title, run.Goal, run.DraftInstruction, run.DraftFeedback}, "\n")
	// Preserve the acronym without routing the English pronoun to IT.
	if topicMatches(text, "IT") || topicMatches(text, "@it") || strings.Contains(text, "指定 it") {
		text += "\nit support"
	}
	return strings.ToLower(text)
}

func (run *collaborationRun) includeRole(id string, p roleProfile, topic string) bool {
	return run.FixedTeam != nil || id != p.ID || run.TrialProfile == id || slices.Contains(run.SelectedRoles, id) ||
		p.matchesTopic(topic) || slices.ContainsFunc(run.Tasks, func(t collaborationTask) bool { return t.ProfileID == id })
}

// An automatic team is only a planning example. Keep custom, explicitly
// chosen and favorite teams. Skip unrelated specialist rosters so they
// cannot reintroduce dozens of roles through the workflow examples.
func (run *collaborationRun) relevantTeam(team *fixedTeam, topic string, present map[string]string) bool {
	if !run.SingleAgent || !team.Builtin || team.ID == run.BasedOnTeamID || topicMatches(topic, strings.ToLower(team.ID)) ||
		topicMatches(topic, strings.ToLower(team.officeDisplayName())) {
		return true
	}
	specialized := false
	for _, m := range team.Members {
		id := m.Profile.ID
		if roleTopics[id] == "" {
			continue
		}
		specialized = true
		p, ok := run.RoleProfiles[id]
		if !ok {
			p = m.Profile
		}
		if present[id] != "" || run.includeRole(id, p, topic) {
			return true
		}
	}
	return !specialized
}

func selectedRoles(refs map[string]roleReference, prefs map[string]string) []string {
	var ids []string
	for id := range roleTopics {
		if _, ok := refs[id]; ok || prefs["role/"+id] == "favorite" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
