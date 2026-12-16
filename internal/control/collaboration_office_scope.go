package control

import (
	"slices"
	"strconv"
	"strings"
)

// A scope is an enrollment and a project on that enrollment, never a path
// supplied by the browser. A blank project explicitly selects the default.
type officeScope struct {
	DeviceID  string `json:"device_id"`
	ProjectID string `json:"project_id"`
}

const (
	officeScopeUnavailable = "工作范围不属于当前可用的协作终端和项目，请重新选择"
	officeScopeMismatch    = "指定员工不在所选终端和项目，请重新分配或在该范围招聘"
	officeScopeChanged     = "会话与指定的工作范围不符，已阻止执行，请重新分配"
	officeFocusInvalid     = "请先关联工作范围，再填写不超过 300 字的文件或模块提示"
)

func sameOfficeScope(a, b *officeScope) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func (run *collaborationRun) defaultScope() officeScope {
	return officeScope{DeviceID: run.DeviceID, ProjectID: run.ProjectID}
}

// Seats never migrate. A new hire on another machine starts a fresh history.
func (run *collaborationRun) memberScope(id string) officeScope {
	if run.Office != nil {
		if scope, ok := run.Office.WorkScopes[id]; ok {
			return scope
		}
	}
	return run.defaultScope()
}

func (run *collaborationRun) scopeAt(index int) officeScope {
	if run.Office != nil && index >= 0 && index < len(run.Office.Messages) {
		if scope := run.Office.Messages[index].Scope; scope != nil {
			return *scope
		}
	}
	return run.defaultScope()
}

func (run *collaborationRun) coordinatorScope() officeScope {
	return run.scopeAt(len(run.History))
}

// Keep one logical assistant without ever resuming a thread on a different
// device or in a different project. Only past messages are eligible.
func (run *collaborationRun) selectOfficeThread() {
	loc := run.coordinatorScope()
	run.ThreadID, run.AgentProjectID = "", ""
	for i := len(run.History) - 1; i >= 0; i-- {
		if run.scopeAt(i) == loc && run.History[i].CoordinatorThreadID != "" && run.sameOfficeMemory(i, len(run.History)) {
			run.ThreadID, run.AgentProjectID = run.History[i].CoordinatorThreadID, run.History[i].AgentProjectID
			return
		}
		if run.sharedRoles() && run.sameOfficeMemory(i, len(run.History)) {
			for _, t := range slices.Backward(run.History[i].Tasks) {
				if run.primaryRole(&t) && t.Status == "completed" && t.ThreadID != "" {
					run.ThreadID, run.AgentProjectID = t.ThreadID, t.ResolvedProjectID
					return
				}
			}
		}
	}
}

func (s *Server) validOfficeScopeLocked(run *collaborationRun, scope officeScope) bool {
	target, err := s.collaborationTargetLocked(run.Group, scope.DeviceID, scope.ProjectID, "", false)
	return err == nil && validateCollaborationAccess(run.AccessMode, target) == nil
}

func (run *collaborationRun) inOfficeScope(id string, scope *officeScope) bool {
	return scope == nil || id == "coordinator" || !run.Office.Guests[id] && run.memberScope(id) == *scope
}

// Check the final reservation, including the project an existing client
// session would actually resume. Do not fall back to another online device.
func (run *collaborationRun) matchesOfficeJob(job collaborationJob) bool {
	if run.Office == nil || run.Loan != nil {
		return true
	}
	i := len(run.History)
	if i >= len(run.Office.Messages) {
		return false
	}
	loc := run.coordinatorScope()
	if job.TaskID != "" {
		task := collaborationTaskIndex(run.Tasks)[job.TaskID]
		if task == nil || task.OfficeGuest || !run.inOfficeScope(task.ProfileID, run.Office.Messages[i].Scope) {
			return false
		}
		loc = run.memberScope(task.ProfileID)
		if loc.DeviceID != task.DeviceID || loc.ProjectID != task.ProjectID || job.Turn.ThreadID != task.ThreadID {
			return false
		}
	} else if job.Turn.ThreadID != run.ThreadID {
		return false
	}
	turn := job.Turn
	return loc.DeviceID == turn.DeviceID && loc.ProjectID == turn.ProjectID &&
		(loc.ProjectID == "" || turn.ExpectedProjectID == "" || turn.ExpectedProjectID == loc.ProjectID)
}

func (run *collaborationRun) scopeSeatName(name string, p roleProfile, loc officeScope) string {
	for _, id := range run.Office.Members {
		other := run.RoleProfiles[id]
		if other.ID == p.ID && run.memberScope(id) != loc && strings.EqualFold(name, other.Name) {
			for n := 2; n <= collaborationMaxTasks+1; n++ {
				candidate := trimCollaborationText(name, 70) + " (" + strconv.Itoa(n) + ")"
				found := false
				for _, seat := range run.Office.Members {
					if strings.EqualFold(run.RoleProfiles[seat].Name, candidate) {
						found = true
						break
					}
				}
				if !found {
					return candidate
				}
			}
		}
	}
	return name
}
