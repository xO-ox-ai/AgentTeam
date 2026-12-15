package control

import (
	"agentteam/internal/l10n"
	"net/http"
)

const (
	defaultCollaborationTemplateID = "default"
	officeTemplateID               = "office"
)

// Templates may build their own planning prompt and add validation rules. All
// templates use the common target, access, task, and dependency validation.
type collaborationTemplate struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	legacy              bool
	planPrompt          func(*Server, *collaborationRun, map[string]bool) string
	validateTasks       func(*collaborationRun, []collaborationTaskSpec) error
	taskInstructions    func(*collaborationRun, *collaborationTask) string
	summaryInstructions func(*collaborationRun) string
}

var collaborationTemplates = []collaborationTemplate{
	{ID: defaultCollaborationTemplateID, Name: "预定流程模式", planPrompt: (*Server).collaborationPlanPromptLocked},
	{ID: officeTemplateID, Name: "办公室模式", planPrompt: (*Server).officePlanPromptLocked},
	{ID: "program", Name: "程序", legacy: true, planPrompt: func(s *Server, run *collaborationRun, online map[string]bool) string {
		return s.collaborationPlanPromptLocked(run, online) + "\n这是程序开发协作。根据用户的目标和已有代码规划改动，标明影响的模块、接口和可执行的验收条件。按真实依赖安排实现、自动化测试及必要的独立代码评审。同一工作区中的并发任务避免写入相同文件。"
	}, taskInstructions: func(_ *collaborationRun, _ *collaborationTask) string {
		return "说明涉及的代码位置和行为变化，给出实际运行的验证命令与结果。补丁、构建包等文件交付物应附可下载的文件链接。"
	},
		summaryInstructions: func(_ *collaborationRun) string {
			return "汇总实现范围、测试与评审结果、交付文件和仍需验证的问题。"
		}},
}

func effectiveCollaborationTemplateID(id string) string {
	if id == "" {
		return defaultCollaborationTemplateID
	}
	return id
}

func findCollaborationTemplate(id string) (collaborationTemplate, bool) {
	id = effectiveCollaborationTemplateID(id)
	for _, template := range collaborationTemplates {
		if template.ID == id {
			return template, true
		}
	}
	return collaborationTemplate{}, false
}

func (s *Server) listCollaborationTemplates(w http.ResponseWriter, r *http.Request, _ browserSession) {
	var available []collaborationTemplate
	messages := l10n.Messages(l10n.Language(r))
	for _, template := range collaborationTemplates {
		if !template.legacy {
			switch template.ID {
			case defaultCollaborationTemplateID:
				template.Name = messages["collaboration.6ad2cb082c"]
			case officeTemplateID:
				template.Name = messages["office.mode"]
			}
			available = append(available, template)
		}
	}
	writeJSON(w, http.StatusOK, available)
}
