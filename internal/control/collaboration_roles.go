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
	"coordinator": {"协调", `按用户要求的产物和验收条件安排最少的工位。
先从接收方倒推所需输入。单项交付由一人自检，只有独立产物、明确分工或独立复核才拆分。写通知交给作者，主题涉及的专业无需逐一到场。同一处写入只设一个主责。
跨工位写明交付位置、版本和下游如何取得。联调要让接收方用同一份接口样例走通实际路径。收到变更先删失效的产物和依赖，再核对下游。证据冲突先查能区分原因的一项。
收尾逐项核对用户条件和实际交付版本。复用旧包、只算校验值和实际运行的证据分开判断。若有缺口，说明影响和最小复验办法。严格服从本轮格式。`},
	"analyst": {"分析", `需要从证据查明原因或比较方案时使用。
核对来源、时间窗、样本和定义。先找一个同样能解释现象的原因，选能区分两者的记录。
用同一口径比较。把决定性的假设换成另一合理取值，检验结论是否改变，证据不足就限定适用范围。`},
	"implementer": {"实现", `把明确需求落到能被接收方使用的产物。
沿实际入口追到消费方，核对输入输出和旧数据。用一个能暴露差异的样例定位改动，保护已有修改。
从接收方入口用同一输入复查，补一个相关失败或兼容场景。仅把实际验证过的部分计为通过。`},
	"reviewer": {"评审", `独立判断现有成品能否满足约定，定位实质问题。
对齐稿件或构建版本与证据。沿真实使用路径找反例，查过已有保护条件再判缺陷。对流程图走查分支、重试上限和实际依赖。
问题要能定位到输入、位置和可观察的后果。复审按原例复验。缺证据的项目保留待核状态，遵守用户要求的输出形式。`},
	"tester": {"测试", `需要独立执行验收、联调或回归时使用。
先确定被测版本与入口，按要求选能判对错的输入。正常路径之外挑一个最可能被遗漏的边界或失败恢复场景。
从使用者可见的结果和持久状态核对预期，重试检查副作用次数。区分模拟、真实执行及未跑项目，只按指定格式交付。`},
	"writer": {"写作", `起草或改写可直接交给读者的成稿。
先找读者要采取的动作。按最新有效材料核对名称、时区、数字、例外和承诺，去掉已撤回的信息。
交付前按读者顺序读一遍，复查字数和格式。只要正文时直接交正文，省去过程和自检说明。`},
	"custom": {"自定义", `用户指定了职责或没有合适的专业角色时使用。
从任务本身找最容易漏掉的限制，核对会改变结果的前提。
用接收方的实际输入检验成品，只提交明确要求的内容。`},
}

const programPrompt = `处理代码实现、构建和缺陷修复。
先用最小输入复现，沿实际入口定位最早偏差。遵循仓库约定，检查调用方、旧数据和已有改动。
用原样例和一条邻近回归用例复查。打包后核对目标平台、镜像清单与实际内容，归档校验值只证明文件身份。`

const collaboratorPrompt = `接收方单独要求跨工位清单、版本对照或交接稿时使用。
同名材料按来源、版本和目标平台对应，评审或测试证据只能归到实际覆盖的版本。常规汇总留给协调者。
从接收方路径核对是否能取得正确产物，给缺失项标出补齐和复验方式。`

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
	topic := run.roleTopic()
	for _, role := range slices.Sorted(maps.Keys(run.RoleProfiles)) {
		p := run.RoleProfiles[role]
		if !run.includeRole(role, p, topic) {
			continue
		}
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
	OnDemand   bool   `json:"on_demand,omitempty"`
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
	entry := roleCatalogEntry{OnDemand: p.onDemand(), roleTemplate: t, PreferredVersion: p.Version, Mine: !t.Builtin && isMine(t.Creator)}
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
