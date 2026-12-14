package control

import (
	"agentteam/internal/l10n"

	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"time"
)

type teamMember struct {
	AssistantCLI  string                       `json:"assistant_cli,omitempty"`
	Profile       roleProfile                  `json:"profile"`
	Count         int                          `json:"count,omitempty"`
	ExecutionMode string                       `json:"execution_mode,omitempty"`
	Model         *collaborationModelSelection `json:"model_selection,omitempty"`
}

type fixedTeam struct {
	GitHubAuthor         string             `json:"github_author,omitempty"`
	Builtin              bool               `json:"builtin,omitempty"`
	AllowAdditionalRoles bool               `json:"allow_additional_roles,omitempty"`
	Preference           string             `json:"preference,omitempty"`
	CanEdit              bool               `json:"can_edit,omitempty"`
	BaseName             string             `json:"base_name,omitempty"`
	Author               string             `json:"author,omitempty"`
	Revision             int                `json:"revision,omitempty"`
	Workflow             *collaborationPlan `json:"workflow,omitempty"`
	TaskTimeoutMinutes   int                `json:"task_timeout_minutes,omitempty"`
	FailureRetries       int                `json:"failure_retries,omitempty"`
	ID                   string             `json:"id"`
	Name                 string             `json:"name"`
	Members              []teamMember       `json:"members"`
	CreatedAt            time.Time          `json:"created_at,omitzero"`
}

func (t *fixedTeam) editableBy(session browserSession) bool {
	if t.Builtin {
		return false
	}
	author := t.Author
	if author == "" {
		parts := strings.Split(t.Name, " · ")
		if len(parts) >= 3 {
			author = parts[len(parts)-2]
		}
	}
	return author != "" && (session.Email != "" && strings.EqualFold(author, session.Email) || session.AccountID != "" && author == session.AccountID)
}

func (s *Server) fixedTeams(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		TemplateOnly         bool               `json:"template_only,omitempty"`
		GitHubAuthor         string             `json:"github_author,omitempty"`
		AllowAdditionalRoles bool               `json:"allow_additional_roles,omitempty"`
		Format               string             `json:"format,omitempty"`
		Workflow             *collaborationPlan `json:"workflow,omitempty"`
		Revision             int                `json:"revision,omitempty"`
		WorkflowSource       string             `json:"workflow_source,omitempty"`
		SourceRevision       int                `json:"source_revision,omitempty"`
		LoopLimits           map[string]int     `json:"loop_limits,omitempty"`
		TaskTimeoutMinutes   int                `json:"task_timeout_minutes,omitempty"`
		FailureRetries       int                `json:"failure_retries,omitempty"`
		ID                   string             `json:"id"`
		Name                 string             `json:"name"`
		Members              []teamMember       `json:"members"`
	}
	if r.Method != http.MethodGet && !decode(w, r, &input) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	data := &s.store.data
	if r.Method == http.MethodGet {
		teams := make([]*fixedTeam, 0, len(data.FixedTeams))
		for _, t := range data.FixedTeams {
			view := *t
			view.CanEdit = t.editableBy(session)
			teams = append(teams, &view)
		}
		sort.Slice(teams, func(i, j int) bool { return teams[i].CreatedAt.After(teams[j].CreatedAt) })
		for _, team := range s.store.builtinTeams {
			teams = append(teams, team.localizedDefault(l10n.Language(r)))
		}
		for i, t := range teams {
			// Never attach an account preference to a shared template or run snapshot.
			view := *t
			view.Preference = data.CatalogPreferences[session.Group]["team/"+t.ID]
			teams[i] = &view
		}
		writeJSON(w, 200, map[string]any{"teams": teams, "selected": data.SelectedTeams[session.Group]})
		return
	}
	var created, previous *fixedTeam
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		if input.Format != "" && input.Format != "agentteam.team.v1" {
			fail(w, 400, "不支持的小队 JSON 格式")
			return
		}
		if r.Method == http.MethodPatch {
			previous = s.store.fixedTeamByID(r.PathValue("id"))
			if previous == nil {
				fail(w, 404, "小队模板不存在")
				return
			}
			if !previous.editableBy(session) {
				fail(w, 403, "可将其他账号的小队另存为自己的模板")
				return
			}
			if input.Revision != previous.Revision {
				fail(w, 409, "模板已更新，请重新打开最新版本")
				return
			}
		}
		name := strings.TrimSpace(input.Name)
		if name == "" || len(name) > 240 {
			fail(w, 400, "请填写小队名称（最多 240 字节）")
			return
		}
		if err := s.store.resolveTeamMembers(input.Members, session, input.Format == "agentteam.team.v1"); err != nil {
			fail(w, 400, err.Error())
			return
		}
		author := session.Email
		if author == "" {
			author = session.AccountID
		}
		if author == "" {
			author = "本地用户"
		}
		now := time.Now().UTC()
		id, revision := uuid(), 1
		if previous != nil {
			id, revision, now = previous.ID, previous.Revision+1, previous.CreatedAt
			author = previous.Author
			if author == "" {
				parts := strings.Split(previous.Name, " · ")
				if len(parts) >= 3 {
					author = parts[len(parts)-2]
				}
			}
		}
		created = &fixedTeam{GitHubAuthor: communityLogin(input.GitHubAuthor), AllowAdditionalRoles: input.AllowAdditionalRoles, ID: id, BaseName: name, Author: author, Revision: revision, Name: fmt.Sprintf("%s · %s · %s", name, author, now.Format(time.RFC3339)), Members: input.Members, CreatedAt: now}
		if previous != nil {
			created.GitHubAuthor = previous.GitHubAuthor
		}
		if input.TaskTimeoutMinutes < 0 || input.TaskTimeoutMinutes > 1440 || input.FailureRetries < 0 || input.FailureRetries > 5 {
			fail(w, 400, "工作轮次限时须为 1–1440 分钟或留空，失败重试须为 0–5 次")
			return
		}
		created.TaskTimeoutMinutes, created.FailureRetries = input.TaskTimeoutMinutes, input.FailureRetries
		if input.Workflow != nil {
			if input.WorkflowSource != "" {
				fail(w, 400, "请选择单一流程来源")
				return
			}
			graph, err := created.importWorkflow(input.Workflow)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			created.Workflow = graph
		}
		if input.WorkflowSource != "" {
			source := data.Collaborations[input.WorkflowSource]
			if source == nil || source.Group != session.Group {
				fail(w, 404, "流程来源不存在")
				return
			}
			if source.Revision != input.SourceRevision {
				fail(w, 409, "来源协作已更新，请重新打开模板编辑器")
				return
			}
			graph, err := created.snapshotWorkflow(source, input.LoopLimits)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			created.Workflow = graph
		}
		if r.URL.Path == "/api/collaboration/teams/preview" {
			writeJSON(w, 200, created)
			return
		}
		if match := s.store.duplicateTeam(created); match != nil {
			duplicateTemplate(w, r, "team", match.ID, match.localizedDefault(l10n.Language(r)).Name, 0)
			return
		}
		if data.FixedTeams == nil {
			data.FixedTeams = map[string]*fixedTeam{}
		}
		data.FixedTeams[created.ID] = created
		input.ID = created.ID
	} else if input.ID != "" && s.store.fixedTeamByID(input.ID) == nil {
		fail(w, 404, "小队模板不存在")
		return
	}
	if data.SelectedTeams == nil {
		data.SelectedTeams = map[string]string{}
	}
	old := data.SelectedTeams[session.Group]
	if created == nil || !input.TemplateOnly {
		data.SelectedTeams[session.Group] = input.ID
	}
	if err := s.store.saveLocked(); err != nil {
		data.SelectedTeams[session.Group] = old
		if created != nil {
			if previous != nil {
				data.FixedTeams[created.ID] = previous
			} else {
				delete(data.FixedTeams, created.ID)
			}
		}
		fail(w, 500, "无法保存固定小队")
		return
	}
	writeJSON(w, 200, map[string]string{"selected": data.SelectedTeams[session.Group]})
}

func (s *Store) resolveTeamMembers(members []teamMember, session browserSession, portable bool) error {
	seen := map[string]bool{}
	workers := 0
	coordinator := false
	if len(members) > collaborationMaxTasks+1 {
		return errors.New("小队工位超过上限")
	}
	for i := range members {
		m := &members[i]
		id := m.Profile.ID
		p, err := s.roleVersion(session.Group, id, m.Profile.roleReference)
		if portable && m.Profile.Prompt != "" {
			in := m.Profile
			if !collaborationIDPattern.MatchString(id) || in.Version < 1 || strings.TrimSpace(in.Name) == "" || len(in.Name) > 240 || len(in.Prompt) > 16000 || strings.TrimSpace(in.Prompt) == "" {
				return errors.New("小队角色需要有效的 ID、版本、名称和职责")
			}
			if _, ok := builtinRoles[in.Role]; !ok {
				return errors.New("小队工位类型无效")
			}
			if _, reserved := builtinRoles[id]; reserved && id != in.Role {
				return errors.New("内置角色 ID 和工位类型不匹配")
			}
			if err != nil || p.Name != in.Name || p.Role != in.Role || p.Prompt != in.Prompt {
				p = roleProfile{roleReference: in.roleReference, Role: in.Role, Name: in.Name, Prompt: in.Prompt, Author: session.Email, CreatedAt: time.Now().UTC()}
			}
		} else if err != nil {
			return err
		}
		if seen[id] || m.Count < 0 || m.Count > collaborationMaxTasks {
			return errors.New("角色重复或数量无效")
		}
		seen[id] = true
		if m.AssistantCLI != "" && (terminalCLIs[m.AssistantCLI] == "" || p.Role == "coordinator" || m.ExecutionMode == "workspace") {
			return errors.New("Use a supported CLI for a text worker / 第三方 CLI 适用于文字工位")
		}
		m.Profile = p
		if m.Model != nil {
			if len(m.Model.Options) > 0 {
				return errors.New("请选择模型和推理强度")
			}
			device := Device{}
			if err := validateCollaborationModel(&device, m.Model); err != nil {
				return err
			}
		}
		if p.Role == "coordinator" {
			if coordinator || m.Count > 1 || m.ExecutionMode != "" {
				return errors.New("每个小队只能配置一名协调员")
			}
			coordinator = true
			continue
		}
		if m.ExecutionMode != "" && m.ExecutionMode != "response" && m.ExecutionMode != "workspace" {
			return errors.New("无效的执行方式")
		}
		workers += max(1, m.Count)
	}
	if workers < 1 || workers > collaborationMaxTasks {
		return errors.New("小队需要 1 至 12 个工作工位")
	}
	return nil
}

func (t *fixedTeam) configuration(available map[string]roleProfile, config *collaborationModelConfig) (map[string]roleProfile, *collaborationModelConfig) {
	profiles := map[string]roleProfile{"coordinator": available["coordinator"]}
	if t.AllowAdditionalRoles {
		for id, p := range available {
			if p.Role != "coordinator" {
				profiles[id] = p
			}
		}
	}
	models := &collaborationModelConfig{Roles: map[string]*collaborationModelSelection{}}
	if config != nil {
		models.Overall = config.Overall
	}
	for _, m := range t.Members {
		key := m.Profile.ID
		if m.Profile.Role == "coordinator" {
			key = "coordinator"
		}
		profiles[key] = m.Profile
		if m.Model != nil {
			models.Roles[key] = m.Model
		}
	}
	return profiles, models
}

func (t *fixedTeam) instructions() string {
	if t == nil {
		return ""
	}
	var b strings.Builder
	if t.AllowAdditionalRoles {
		b.WriteString("\n优先使用以下固定工位，保留指定人数、分工和流程。职责不足时，自行从本轮可用角色增补工位，无需提问。增补节点使用新 ID 并按实际输入填写依赖。")
	} else {
		b.WriteString("\n固定小队有优先权。只能从以下工作角色派工，每个所选角色都要使用。按下列数量安排独立工位。")
	}
	for _, m := range t.Members {
		if m.Profile.Role == "coordinator" {
			continue
		}
		fmt.Fprintf(&b, "\nrole=%s, profile_id=%s", m.Profile.Role, m.Profile.ID)
		if m.Count > 0 {
			fmt.Fprintf(&b, "，恰好 %d 个工位", m.Count)
		} else {
			b.WriteString("，至少一个，数量按任务确定")
		}
		if m.ExecutionMode != "" {
			fmt.Fprintf(&b, "，execution_mode=%s", m.ExecutionMode)
		}
	}
	if t.Workflow != nil {
		raw, _ := json.Marshal(t.Workflow)
		fmt.Fprintf(&b, "\n固定流程如下。逐个沿用节点 ID，结合当前目标填写 detail 和本次账号的 device_id、project_id。系统将按模板恢复节点职责、依赖、判定和返工次数。\n%s", raw)
	}
	return b.String()
}

func (t *fixedTeam) validateTasks(tasks []collaborationTaskSpec, edited bool, config *collaborationModelConfig) collaborationValidationIssues {
	if t == nil {
		return nil
	}
	allowed := map[string]teamMember{}
	counts := map[string]int{}
	for _, m := range t.Members {
		if m.Profile.Role != "coordinator" {
			allowed[m.Profile.ID] = m
		}
	}
	var issues collaborationValidationIssues
	for _, task := range tasks {
		id := task.ProfileID
		if id == "" {
			id = task.Role
		}
		m, ok := allowed[id]
		if !ok && t.AllowAdditionalRoles {
			continue // General task validation also checks the run's role snapshot.
		}
		if !ok || m.Profile.Role != task.Role {
			issues = append(issues, taskValidationIssue(task.ID, "role", "此角色不属于固定小队", "选择小队内的角色。"))
			continue
		}
		counts[id]++
		if m.ExecutionMode != "" && m.ExecutionMode != task.ExecutionMode {
			issues = append(issues, taskValidationIssue(task.ID, "execution_mode", "执行方式与固定小队不符", "使用小队指定的执行方式。"))
		}
		if edited && !reflect.DeepEqual(task.ModelSelection, config.forRole(id)) {
			issues = append(issues, taskValidationIssue(task.ID, "model_selection", "模型配置与固定小队不符", "恢复小队模型配置。"))
		}
	}
	for _, m := range t.Members {
		if m.Profile.Role == "coordinator" {
			continue
		}
		n := counts[m.Profile.ID]
		if n == 0 || m.Count > 0 && n != m.Count {
			issues = append(issues, collaborationValidationIssue{Field: "tasks", Message: fmt.Sprintf("固定小队的「%s」工位数量不符（现有 %d）", m.Profile.Name, n), Suggestion: "按所选小队配置调整草案。"})
		}
	}
	return issues
}
