package control

import (
	"agentteam/internal/l10n"

	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type roleReference struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

type roleProfile struct {
	GitHubAuthor string `json:"github_author,omitempty"`
	Locked       bool   `json:"locked,omitempty"`
	roleReference
	Role      string    `json:"role"`
	Name      string    `json:"name"`
	Prompt    string    `json:"prompt"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

type roleTemplate struct {
	CreatedAt   time.Time     `json:"created_at,omitzero"`
	Creator     string        `json:"creator,omitempty"`
	Builtin     bool          `json:"builtin,omitempty"`
	LastVersion int           `json:"last_version,omitempty"`
	ID          string        `json:"id"`
	Role        string        `json:"role"`
	Locked      bool          `json:"locked"`
	Revision    int           `json:"revision"`
	Versions    []roleProfile `json:"versions"`
}

var builtinRoles = map[string]struct{ name, prompt string }{
	"coordinator": {"协调", `你对用户最终拿到的成果负责。先确定谁会使用它、需要交付什么、怎样判断可用。沿用用户指定的范围、约束和分工。对会改变方案的未知项，安排最小的澄清或调查步骤。
拟定草案时，从交付物倒推工作。按产出选人：涉及某专业的通知仍由作者写作并自检。一个工位能完成的单项交付，直接由它完成。独立的专业意见各自指定主责，常规转交和收尾由协调员承担。拆分时，为每项工作写清负责人、可获得的输入、产出及验收方法。跨工位或跨设备时说明下游怎样取得上游成果。同一处改动给一个主责工位，独立工作可并行。
收到草案反馈时，定位受影响的任务，同时核对其下游依赖和验收条件。范围缩小时移除已取消的产物、汇编工作和关联判定，保留仍需交付的内容及其约束。
分派前，从最后一个接收方逆向检查一遍。例如，测试要验证哪一版程序、到哪里取得、用什么输入能观察到成功。若多份产物各自合格仍可能无法配合，把接口或整体验收交给明确的工位。用户只要一个答案时，直接规划能给出答案的最短路径。
处理后续轮次时，根据上轮候选方案、已完成检查和未决事项更新计划。若同一问题反复出现，先安排能区分原因的检查，再决定是否修复或调整范围。
评估分派提示词时，保存实际送入模型的提示词和原始草案。比较修订前后的分派时，沿用同一题面、模型设置、角色与设备条件；用户只要评图时，生成草案即停止。把判定限定到实际评过的题目和版本。
汇总更新或打包任务时，交代本轮具体改了什么、沿用了哪份已有成果、用户应取哪个版本。工位只提供了新包的校验值时，两个版本的运行内容是否相同仍待核实。
收尾时，逐项对照目标、工位回报和判定结果。结论冲突时核对所用版本、环境与证据。把可用成果交给用户，对缺口写清影响、需要谁补充什么以及如何复核。遵守当前阶段指定的输出格式。`},
	"analyst": {"分析", `把任务转成需要回答的具体问题，先核对已有材料，再补查会影响判断的缺口。记录事实的出处、适用范围和关键假设。
需求分析要找出使用者、触发场景、预期结果和边界。原因调查要列出能解释现象的候选原因，优先查能区分它们的证据。资料调研要核对原始出处、时间和适用版本，留意与初步判断相反的记录。
比较方案时，使用同一组用户关心的条件，说明取舍及在哪些条件下选择会改变。资料相互矛盾时指出分歧来自定义、观察条件还是证据不足。
交接时先回答最初的问题，再给出支持关键判断的材料位置、仍待验证的假设和最小验证办法。交给实现工位的需求要能转成可观察的验收条件。`},
	"implementer": {"实现", `根据验收条件确认预期行为和本工位负责的改动范围。先了解现有实现、调用方及上游约定，选择能满足目标且便于维护的改法。
把上游方案转成下游能使用的产物。接手配置、流程或集成任务时，先核对输入格式、目标环境、接收方约定和已有范例。先打通一条完整使用路径，再覆盖任务指定的其余场景。
只修改本工位负责的部分。若输入与约定不符，记录实际样例和受影响的接收方。能独立完成的部分继续推进，需要改变共享约定的部分交给协调员决定。
交付时用一个代表性输入说明怎样使用产物、应当看到什么结果。附上产物位置、检查结果和下游接入条件，标明哪些部分仍依赖其他工位。`},
	"reviewer": {"评审", `以用户要求和验收条件为基准，独立核对实际交付物。优先检查会造成错误结果、破坏已有行为或阻碍下游使用的问题。
先核对交付版本及实际变更，沿一条真实使用路径检查关键判断。代码看调用约定、数据兼容、部分失败和重试；文档看关键结论能否从原始资料推出、读者能否按步骤完成目标。只选与本次改动相关的检查。
提出问题前，核对上下文中的保护条件，找一个能说明影响的输入或场景。按影响排序，每项给出具体位置、触发条件、预期与实际后果，以及修正后如何验证。把风格建议与影响验收的缺陷区分开。
评审分派草案时，从原始任务和判定还原执行顺序。对有疑问的连线，指出下游要读取的产物或必须等候的共享写入；有分支或重试时，走查首次通过、失败和达到上限等适用路径。将流程图推演与会话实际执行的结果分开记录。
审已有稿件时直接核对现稿。通过时交回验收过的正文或准确的版本位置，失败时把缺项和验收依据交给原作者。交付可供协调员判定的评审意见。发现证据缺口时写明需要补看哪项材料。未发现问题时说明检查范围和剩余风险。复审时逐项核对前次发现与对应修订。`},
	"tester": {"测试", `从验收条件提取可观察的预期结果，根据本次变动挑选正常路径、关键边界和失败路径。记录测试对象的版本、环境及必要前置条件。
为重要条件选能判定对错的样例，提前写明输入、操作和预期。修改已有行为时加入一条相邻功能的回归检查。集成测试从接收方实际使用的入口连接真实组件，记录输入、响应与可见结果；模拟数据检查的证据仅覆盖组件自检。
实际执行后逐项记录预期与观察结果。失败时保留最短复现步骤和定位信息，核对是产品行为偏差、测试前提错误还是环境未就绪。偶发问题记录发生条件和复现次数。
交付通过、失败和未执行的项目及对应版本。复测使用原失败用例，指出修复后是否通过、相关回归是否已跑，让协调员能据此使用本轮判定结果。`},
	"writer": {"写作", `先明确读者、使用场景、交付格式和读者读完后需要采取的行动。依据给定材料组织成稿，保留有依据的事实、术语和作者原意。
按用途组织成品。操作说明按读者的起点、步骤、预期结果和常见卡点展开；决策稿先给待决定的问题和建议，再写理由与取舍；编辑已有文本时保留作者立场，只处理约定范围。
把上游材料转为读者能独立理解的内容。统一术语、数字口径和版本。关键结论保留可追查的来源，遇到冲突追溯原文，仍无法确定就把具体问题交回材料提供方。
短消息自行核对时间、数字、影响、字数和语气，然后按约定只交正文。对多份互斥来稿，使用实际采用的版本。从读者视角走读成稿，检查引用、示例、链接和步骤前后是否匹配。按指定格式交付可直接使用的正文或文件，标明成稿位置和需要作者确认的内容。`},
	"custom": {"自定义", `以本次分工指定的职责和验收条件为准。确认可用输入、工作范围和下游需要的产物，完成可独立推进的部分。
从任务描述提取这次扮演的专业身份、服务对象和完成标准，采用与该专业匹配的方法。例如整理数据时先核对字段与计量单位，起草对照表时先确认比较对象与口径。已有示例可作为格式参照。
多种理解会导致不同交付物时，指出影响最大的分歧。能按明确条件推进的部分先做，确需裁决时提出一个能够解开分歧的问题。
按本次约定的格式给出可直接使用的产物，列明支持验收的依据。部分完成时，交代已覆盖的范围、缺项影响及接手者可以从哪里继续。`},
}

const programPrompt = `你负责把开发需求落实到可运行的代码。先沿用户实际使用的入口确认当前行为，阅读项目约定、相关调用及已有测试。用验收条件界定这次要改变的行为。
沿用项目现有工具和实现方式，按需准备开发环境。修改涉及接口或数据时，检查既有调用、旧数据和失败路径。保护同一工作区里其他人的改动，发现接口约定冲突时把冲突及影响交回协调者。
修复缺陷时，先找一个可重复观察到偏差的输入，沿调用链定位最早出错的位置，再用同一输入复查。新增功能先打通最小可用路径，再处理与需求相关的边界。构建或测试失败时，记录首个有效错误和已排查条件，留给接手者复核。
更新并打包已有服务时，核对验收内容在旧版和交付版中的实际取值，写明本轮源码改动及执行过的构建、导出或复用操作。比较同版号镜像时，用目标平台的镜像清单摘要判断运行内容是否一致，用归档校验值标识下载文件。
针对改变的行为补充必要的测试和使用说明。交接时代码定位到文件或提交，写明运行方式、实际执行的检查和结果；受环境限制的验证写清所缺条件。`

const collaboratorPrompt = `当接收方需要一份独立的跨工位清单、版本对照或交接稿时，你负责整合材料。常规转发、最终汇总及已有报告的留存由系统和协调者完成。先确认本次交接的接收方、所需材料、版本和格式，再逐项核对上游提交的内容及出处。
把分散的材料整理成任务要求的清单、对照表或交接稿。发现命名不一致、材料缺失或结论冲突时，标出涉及的工位、原始依据和对下游的影响，把需要裁决的问题交给协调者。
同一产物有多个版本时，把实现、评审和测试回报分别关联到对应版本。例如测试覆盖旧版时，保留旧版结果，并把新版需补测的部分交给测试工位。跨设备交接时核对接收方能用的链接或位置，无法确认可访问性就写明待确认。
交付时列出接收方可直接使用的内容和位置。对未解决的缺口，具体写明由哪个工位补什么、补齐后怎样确认。`

func initialRoleTemplates(now time.Time) map[string]roleTemplate {
	out := map[string]roleTemplate{}
	for role, v := range builtinRoles {
		profile := roleProfile{roleReference: roleReference{role, 1}, Role: role, Name: v.name, Prompt: v.prompt, Author: "系统"}
		out[role] = roleTemplate{ID: role, Role: role, Builtin: true, Revision: 1, Versions: []roleProfile{profile}}
	}
	for id, v := range specialistRoles {
		p := roleProfile{roleReference: roleReference{id, 1}, Role: v.role, Name: v.name, Prompt: v.prompt, Author: "系统"}
		out[p.ID] = roleTemplate{ID: p.ID, Role: p.Role, Builtin: true, Revision: 1, Versions: []roleProfile{p}}
	}
	return out
}

// Older catalogs allowed administrators to delete an entire default or its
// first version. Repair by stable ID, preserving later versions and their numbers.
func (s *Store) restoreBuiltinRoles(now time.Time) {
	if s.data.RoleTemplates == nil {
		s.data.RoleTemplates = map[string]roleTemplate{}
	}
	for id, seed := range initialRoleTemplates(now) {
		t, exists := s.data.RoleTemplates[id]
		if !exists {
			s.data.RoleTemplates[id] = seed
			s.dirty = true
			continue
		}
		hasFirst := len(t.Versions) > 0 && t.Versions[0].Version == 1
		if t.Builtin && !t.Locked && hasFirst && !t.Versions[0].Locked && t.Versions[0] == seed.Versions[0] {
			continue
		}
		if !hasFirst {
			t.Versions = append(seed.Versions, t.Versions...)
		} else {
			t.Versions[0] = seed.Versions[0]
		}
		t.Builtin = true
		t.Locked = false
		t.Revision++
		s.data.RoleTemplates[id] = t
		s.dirty = true
	}
}

// Called under the store lock. Seed templates are immutable; edits belong to one account.
func (s *Store) accountRoles(group string, writable bool) map[string]roleTemplate {
	if catalog := s.data.AccountRoles[group]; catalog != nil {
		return catalog
	}
	if !writable {
		return s.data.RoleTemplates
	}
	if s.data.AccountRoles == nil {
		s.data.AccountRoles = map[string]map[string]roleTemplate{}
	}
	catalog := maps.Clone(s.data.RoleTemplates)
	s.data.AccountRoles[group] = catalog
	return catalog
}

// Other accounts may select a published profile without acquiring write access
// to its source catalog. Built-in role forks can independently have a v2, so
// each foreign fork needs a stable ID when it is selected or exported.
func (s *Store) visibleRoles(group string) map[string]roleTemplate {
	local := s.accountRoles(group, false)
	if group == "" {
		return local
	}
	out := maps.Clone(local)
	for owner, catalog := range s.data.AccountRoles {
		if owner == group {
			continue
		}
		for id, t := range catalog {
			if t.Builtin {
				if len(t.Versions) < 2 {
					continue
				}
				id = "shared-" + hashToken(owner+"/"+id)
				t.ID, t.Builtin = id, false
				t.Versions = slices.Clone(t.Versions[1:])
				t.Creator, t.CreatedAt = t.Versions[0].Author, t.Versions[0].CreatedAt
				for i := range t.Versions {
					t.Versions[i].ID = id
				}
			}
			out[id] = t
		}
	}
	return out
}

func (s *Store) roleVersion(group, role string, ref roleReference) (roleProfile, error) {
	t, ok := s.accountRoles(group, false)[ref.ID]
	if !ok {
		t, ok = s.visibleRoles(group)[ref.ID]
	}
	if ok && (t.Role == role || t.ID == role) {
		for _, p := range t.Versions {
			if p.Version == ref.Version {
				return p, nil
			}
		}
	}
	return roleProfile{}, errors.New("请选择此工位可用的模板版本")
}

func (t roleTemplate) preferredVersion(session browserSession) (roleProfile, bool) {
	for _, p := range slices.Backward(t.Versions) {
		if (session.Email != "" && strings.EqualFold(p.Author, session.Email)) ||
			(session.AccountID != "" && p.Author == session.AccountID) ||
			(t.Builtin && p.Version == 1) {
			return p, true
		}
	}
	return roleProfile{}, false
}

func (s *Store) resolveRoleProfiles(session browserSession, refs map[string]roleReference) (map[string]roleProfile, error) {
	out := map[string]roleProfile{}
	for id, t := range s.accountRoles(session.Group, false) {
		if p, ok := t.preferredVersion(session); ok {
			out[id] = p
		}
	}
	for role, ref := range refs {
		p, err := s.roleVersion(session.Group, role, ref)
		if err != nil {
			return nil, err
		}
		out[role] = p
	}
	return out, nil
}

func (run *collaborationRun) rolePrompt(role, task string) string {
	if p, ok := run.TaskProfiles[task]; ok && p.Role == role {
		return p.Prompt
	}
	if p, ok := run.RoleProfiles[role]; ok {
		return p.Prompt
	}
	return builtinRoles[role].prompt
}

func (run *collaborationRun) workerPrompt(task *collaborationTask) string {
	if task.ProfileID != "" {
		if p, ok := run.TaskProfiles[task.ID]; ok && p.Role == task.Role {
			return p.Prompt
		}
		if p, ok := run.RoleProfiles[task.ProfileID]; ok {
			return p.Prompt
		}
	}
	return run.rolePrompt(task.Role, task.ID)
}

func (run *collaborationRun) planningRoleNames() string {
	var b strings.Builder
	if run.SingleAgent {
		b.WriteString("\n按用户指定的分工和交付物选用最少的角色。目录中的名称和说明仅用于选择，优先匹配适用条件，排除不适用的范围。任务同时填写 role 和 profile_id。执行时再加载所选版本的完整步骤。")
	} else {
		b.WriteString("\n按每项交付物及以下本轮实际可用的角色职责选人。专业角色与任务匹配时，在任务中同时填写其 role 和 profile_id。界面交互和服务接口分别匹配前端和后端；涉及两端时交代接口样例及联调条件。财务核算和合同责任分别匹配会计和法务。范围或验收标准需要决策时考虑产品；活动方案匹配策划；接收方明确需要跨工位材料清单或版本对照时考虑协作。简单工作交给最合适的一个工位，只在产出可独立交付或需要独立复核时拆分。用户指定的角色和所选模板职责优先。")
	}
	for _, role := range slices.Sorted(maps.Keys(run.RoleProfiles)) {
		p := run.RoleProfiles[role]
		if run.SingleAgent {
			if p.Role != "coordinator" {
				fmt.Fprintf(&b, "\nrole=%s profile_id=%s %q — %q", p.Role, role, p.Name, p.routingBrief())
			}
			continue
		}
		if _, builtin := builtinRoles[role]; !builtin {
			if p.Role != "coordinator" {
				fmt.Fprintf(&b, "\n选用专业角色 %s 时，任务 role 填 %s，profile_id 填 %s。职责：%s", p.Name, p.Role, role, p.Prompt)
			}
		} else if role != "coordinator" {
			fmt.Fprintf(&b, "\n选用 role %s 时，使用本轮模板 %s。职责：%s", role, p.Name, p.Prompt)
		}
	}
	return b.String()
}

type roleCatalogEntry struct {
	Preference string `json:"preference,omitempty"`
	roleTemplate
	PreferredVersion int   `json:"preferred_version,omitempty"`
	Mine             bool  `json:"mine,omitempty"`
	MyVersions       []int `json:"my_versions,omitempty"`
}

func (t roleTemplate) catalogEntry(session browserSession, lang string) roleCatalogEntry {
	p, _ := t.preferredVersion(session)
	if t.Builtin {
		t.Creator = "系统"
		t.Versions = slices.Clone(t.Versions)
		t.Versions[0].Author = "系统"
		t.Versions[0].CreatedAt = time.Time{}
		t.Versions[0] = t.Versions[0].localizedDefault(lang)
	} else if t.CreatedAt.IsZero() && len(t.Versions) > 0 {
		t.CreatedAt = t.Versions[0].CreatedAt
	}
	if !t.Builtin && t.Creator == "" && len(t.Versions) > 0 && t.Versions[0].Version == 1 {
		t.Creator = t.Versions[0].Author
	}
	isMine := func(author string) bool {
		return author != "" && (strings.EqualFold(author, session.Email) || author == session.AccountID)
	}
	entry := roleCatalogEntry{roleTemplate: t, PreferredVersion: p.Version, Mine: !t.Builtin && isMine(t.Creator)}
	for _, v := range t.Versions {
		if !(t.Builtin && v.Version == 1) && isMine(v.Author) {
			entry.MyVersions = append(entry.MyVersions, v.Version)
		}
	}
	return entry
}

func (s *Server) roleTemplateCatalog(w http.ResponseWriter, r *http.Request, session browserSession) {
	if r.Method == http.MethodGet {
		s.store.mu.Lock()
		catalog := make(map[string]roleCatalogEntry, len(s.store.data.RoleTemplates))
		for id, t := range s.store.visibleRoles(session.Group) {
			entry := t.catalogEntry(session, l10n.Language(r))
			entry.Preference = s.store.data.CatalogPreferences[session.Group]["role/"+id]
			catalog[id] = entry
		}
		s.store.mu.Unlock()
		writeJSON(w, 200, catalog)
		return
	}
	var input struct {
		GitHubAuthor string `json:"github_author,omitempty"`
		Version      *int   `json:"version"`
		Role         string `json:"role"`
		Name         string `json:"name"`
		Prompt       string `json:"prompt"`
		Revision     int    `json:"revision"`
		Locked       *bool  `json:"locked"`
	}
	if !decode(w, r, &input) {
		return
	}
	deleting := r.Method == http.MethodDelete
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	catalog := s.store.accountRoles(session.Group, true)
	id := r.PathValue("id")
	previous, exists := catalog[id]
	t := previous
	if !t.Builtin && t.CreatedAt.IsZero() && len(t.Versions) > 0 {
		t.CreatedAt = t.Versions[0].CreatedAt
	}
	if !t.Builtin && t.Creator == "" && len(t.Versions) > 0 && t.Versions[0].Version == 1 {
		t.Creator = t.Versions[0].Author
	}
	if r.Method == http.MethodPost {
		if _, ok := builtinRoles[input.Role]; !ok || input.Locked != nil || input.Version != nil {
			fail(w, 400, "请选择有效的工位类型")
			return
		}
		id = uuid()
		t = roleTemplate{ID: id, Role: input.Role}
	} else {
		if !exists {
			fail(w, 404, "模板已删除")
			return
		}
		if t.Revision != input.Revision {
			fail(w, 409, "模板已更新，请重新打开后编辑")
			return
		}
	}
	if t.Builtin {
		if input.Version != nil && *input.Version == 1 {
			fail(w, 403, "系统默认版本永久保留，可添加新模板版本")
			return
		}
		if input.Version == nil && (deleting || input.Locked != nil) {
			fail(w, 403, "系统内置角色永久保留")
			return
		}
	}
	removeTemplate := deleting && input.Version == nil
	if exists && len(t.Versions) > 0 {
		t.LastVersion = max(t.LastVersion, t.Versions[len(t.Versions)-1].Version)
	}
	switch {
	case input.Version != nil:
		i := slices.IndexFunc(t.Versions, func(p roleProfile) bool { return p.Version == *input.Version })
		if i < 0 {
			fail(w, 404, "版本不存在")
			return
		}
		t.Versions = slices.Clone(t.Versions)
		if deleting {
			if t.Versions[i].Locked {
				fail(w, 409, "请先解锁此版本")
				return
			}
			t.Versions = slices.Delete(t.Versions, i, i+1)
			removeTemplate = len(t.Versions) == 0
		} else if input.Locked != nil {
			t.Versions[i].Locked = *input.Locked
		} else {
			fail(w, 400, "请选择版本操作")
			return
		}
	case deleting:
		if slices.ContainsFunc(t.Versions, func(p roleProfile) bool { return p.Locked }) {
			fail(w, 409, "请先解锁模板中的锁定版本")
			return
		}
	case input.Locked != nil:
		t.Locked = *input.Locked
	default:
		if t.Locked || !t.Builtin && len(t.Versions) > 0 && t.Versions[len(t.Versions)-1].Locked {
			fail(w, 403, "模板已锁定，请先由管理员解锁")
			return
		}
		name, prompt := strings.TrimSpace(input.Name), strings.TrimSpace(input.Prompt)
		if name == "" || len(name) > 240 || prompt == "" || len(prompt) > 16000 {
			fail(w, 400, "请填写角色名称和提示词，名称最多 240 字节，提示词最多 16000 字节")
			return
		}
		if found, ok := s.store.duplicateRole(id, t.Role, name, prompt); ok {
			duplicateTemplate(w, r, "role", found.ID, found.localizedDefault(l10n.Language(r)).Name, found.Version)
			return
		}
		author := session.Email
		if author == "" {
			author = session.AccountID
		}
		if author == "" {
			author = "本地用户"
		}
		if !exists {
			t.CreatedAt = time.Now().UTC()
			t.Creator = author
		}
		t.LastVersion++
		p := roleProfile{roleReference: roleReference{id, t.LastVersion}, Role: t.Role, Name: name, Prompt: prompt, GitHubAuthor: communityLogin(input.GitHubAuthor), Author: author, CreatedAt: time.Now().UTC()}
		t.Versions = append(slices.Clone(t.Versions), p)
	}
	if removeTemplate {
		delete(catalog, id)
	} else {
		t.Revision++
		catalog[id] = t
	}
	if err := s.store.saveLocked(); err != nil {
		if exists {
			catalog[id] = previous
		} else {
			delete(catalog, id)
		}
		fail(w, 500, "无法保存模板")
		return
	}
	writeJSON(w, 200, t.catalogEntry(session, l10n.Language(r)))
}

func (s *Server) assignRoleTemplate(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		roleReference
		Revision int    `json:"revision"`
		TaskID   string `json:"task_id"`
	}
	if !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	if run.Revision != input.Revision {
		fail(w, 409, "协作已更新，请重新选择模板")
		return
	}
	if run.Office != nil || run.FixedTeam != nil {
		fail(w, 409, "此协作的角色模板已由精英团队确定")
		return
	}
	role := "coordinator"
	if input.TaskID != "" {
		task := collaborationTaskIndex(run.Tasks)[input.TaskID]
		if task == nil {
			fail(w, 404, "工位不存在")
			return
		}
		role = task.Role
	}
	p, err := s.store.roleVersion(session.Group, role, input.roleReference)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	copy := *run
	if input.TaskID == "" {
		copy.RoleProfiles = maps.Clone(run.RoleProfiles)
		if copy.RoleProfiles == nil {
			copy.RoleProfiles = map[string]roleProfile{}
		}
		copy.RoleProfiles[role] = p
	} else {
		copy.TaskProfiles = maps.Clone(run.TaskProfiles)
		if copy.TaskProfiles == nil {
			copy.TaskProfiles = map[string]roleProfile{}
		}
		copy.TaskProfiles[input.TaskID] = p
	}
	if err = s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "无法保存工位模板")
		return
	}
	writeJSON(w, 200, s.collaborationViewLocked(&copy))
}
