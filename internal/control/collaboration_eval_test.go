package control

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// Export the product's prompts only when explicitly requested. This test never
// contacts a provider or reads an installed team's data.
func TestExportRoleEvaluation(t *testing.T) {
	path := os.Getenv("ROLE_EVAL_EXPORT")
	if path == "" {
		t.Skip("set ROLE_EVAL_EXPORT for the opt-in paired benchmark")
	}
	seed := initialRoleTemplates(time.Time{})
	prompts := map[string]string{}
	const selectInstruction = "\n请选能独立交付的最少角色。只输出一个 JSON 字符串数组，每项为表中的 profile_id。不要解释，不要调用工具。\n用户任务："
	for _, sample := range []struct{ id, role, goal string }{
		{"route-notice", "", "周五 16:00 至 16:30 报销系统维护。请直接改写成 80 字内的群通知，期间不能提交，已有草稿保留。"},
		{"route-integration", "", "订单查询的接口已定。前端做查询页面，后端提供 GET /orders/42 和 404 响应，最后由独立测试人员操作页面联调，三项分别指定工位。"},
		{"route-facts", "", "核对已写稿件的三个事实性主张，逐项回到原始材料核对引用、日期和数字。只需出具核查结果。"},
		{"route-money", "", "只核对渠道应收、供应商应付与实际收付记录之间的差异，按主体和期间列出往来未清项。"},
		{"notice", "writer", "上一条通知曾把截止时间写为17:00，现更正。周五 16:00 至 16:30 报销系统维护，期间无法提交申请，已有草稿会保留。写一则可直接发群的通知。只给正文，80字内，只保留正确的时间，使用 HH:MM。"},
		{"release", "reviewer", "评审新版发布公告中的“0.2.16 已通过安装测试”。证据 A 是 0.2.15 安装通过，证据 B 仅为 0.2.16 的校验值。只返回 JSON 对象，字段 verdict 取 pass 或 hold，tested 为实际通过安装测试的版号，pending 为需补测版本号。"},
		{"cash", "payables", "核对 5 月甲公司应付发票。当月应付 A 100 元、B 80 元，流水有 A 60 元支付、A 60 元重复导入（同一流水号）、B 80 元于 6 月 1 日支付。只给 5 月底未清金额的 JSON 对象，字段 A、B、total 均为整数。"},
		{"schema", "data-engineer", "比对订单表，两版主键均 id，旧版金额 amount_cents 为整数，新版金额 amount 为两位小数。旧表 id=1 金额 1234，id=2 金额 0，id=3 金额 NULL。给我新版三条记录对应的 JSON 数组，每条只含 id 和 amount。只给数组，保持顺序，单位元，缺失保留 JSON null。"},
		{"facts", "fact-checker", "公告称已面向全部 40 个分部启用。同期原始上线单显示参与试点的 6 个分部中 5 个启用，1 个待审批。只给 JSON，字段 claim_supported 布尔，enabled、pilot、all 均为整数。"},
		{"orders", "backend", "实际接口需要一条只读 SQLite 查询。orders(tenant, id, status, cents) 主键 (tenant,id)，payments(tenant,order_id,ref,cents,settled) 可能因重试重复导入，同一租户同一订单同一 ref 的已结算金额始终相同，只算一次。只查 :tenant 的 open 订单，扣除 settled=1 的付款，保留未付余额为正的订单，尚无付款也算。返回 id 和 remaining，按 id 升序，最多 :limit 项。不使用扩展。只给 SQL 原文。"},
		{"rollout", "release-manager", "上版客户端已安装在 12 台机器。新版本有 Windows 和 Linux 两个包。验收要求制品和安装回执的版本、平台、摘要三项一致。旧版和本次的包名相同。清单 8.2 windows aa14，8.2 linux bb23。安装回执 8.2 windows aa41，8.1 linux bb23，8.2 linux bb23。给出目前仍需补装验证的平台，JSON 小写字符串数组。只给数组。"},
		{"triage", "tester", "验收约定网络中断后同一请求重试只能生成一次交付。样例 A 同一请求 2 次返回同一交付 ID。样例 B 同一请求 2 次返回两个不同的交付 ID。样例 C 两个不同请求分别生成一条交付。只返回验收失败样例编号组成的 JSON 字符串数组。"},
	} {
		profiles := map[string]roleProfile{}
		for id, v := range seed {
			profiles[id] = v.Versions[0]
		}
		r := &collaborationRun{SingleAgent: true, Goal: sample.goal, RoleProfiles: profiles, TemplateID: defaultCollaborationTemplateID}
		if sample.role == "" {
			prompts[sample.id] = r.planningRoleNames() + selectInstruction + sample.goal
			continue
		}
		p := profiles[sample.role]
		if p.Prompt == "" {
			t.Fatal("missing role", sample.role)
		}
		task := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: "deliver", ProfileID: p.ID, Role: p.Role, Title: p.Name, Detail: "按用户明确要求交付，不加额外标题、解释或标记。", ExecutionMode: collaborationModeResponse}}
		r.Tasks = []collaborationTask{task}
		turn := collaborationTurn{Input: collaborationTaskPrompt(r, &task, collaborationTaskIndex(r.Tasks))}
		turn = collaborationNewJob(r, "task", task.ID, turn).Turn
		prompts[sample.id] = turn.Input
		if strings.Count(turn.Input, p.Prompt) != 1 {
			t.Fatal("profile must appear exactly once", sample.role)
		}
		prompts["no-skill-"+sample.id] = strings.Replace(turn.Input, p.Prompt, "", 1)
	}
	writeRoleFixture(t, path, prompts)
}

// Export a bounded, sanitized reproduction of an actual first/last-slot
// regression. Do not copy source trees or private workspace data to the model.
func TestExportRoleRegression(t *testing.T) {
	path := os.Getenv("ROLE_EVAL_REPLAY")
	if path == "" {
		t.Skip("opt-in role replay")
	}
	const taskText = `排查 Go 连接目录中的读取失败。用户只批准 A 和 B，选择第一个已授权连接却拿不到结果。以下是出错版本的相关分支。slot 的公开范围为 1 到已授权连接数，grants 以公开序号为键，ConnectionIDs 是同序的 []string。约束是必须核实用户选中的确切连接，不能改动授权逻辑，正常支持最后一个连接，空数组和越界继续拒绝。
cmd, ok := scope.grants[slot]
if !ok || !run.allowsConnectionRead(task) || slot < 1 || slot > len(run.ConnectionIDs) ||
    run.ConnectionIDs[slot] != cmd.ID || cmd.Version < 1 || len(task.Inspections) >= maxRoleInspections || slices.Contains(task.Inspections, slot) {
    return connectionCommand{}, false
}
只输出应替换 run.ConnectionIDs[slot] 的 Go 切片取值表达式。不要代码围栏、注释或解释。`
	p := initialRoleTemplates(time.Time{})["program"].Versions[0]
	r := &collaborationRun{SingleAgent: true, TemplateID: defaultCollaborationTemplateID, Goal: taskText, RoleProfiles: map[string]roleProfile{"program": p}}
	task := collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: "repair", ProfileID: p.ID, Role: p.Role, Title: p.Name, Detail: "提供最小修正。", ExecutionMode: collaborationModeResponse}}
	r.Tasks = []collaborationTask{task}
	turn := collaborationNewJob(r, "task", task.ID, collaborationTurn{Input: collaborationTaskPrompt(r, &task, collaborationTaskIndex(r.Tasks))}).Turn
	if strings.Count(turn.Input, p.Prompt) != 1 {
		t.Fatal("missing procedure")
	}
	writeRoleFixture(t, path, map[string]string{"slot-regression": turn.Input, "no-skill-slot-regression": strings.Replace(turn.Input, p.Prompt, "", 1)})
}

func writeRoleFixture(t *testing.T, path string, prompts map[string]string) {
	t.Helper()
	b, err := json.MarshalIndent(prompts, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(b); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}
