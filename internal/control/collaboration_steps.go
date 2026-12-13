package control

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// These settings are portable. Recipients and submitted signatures are private to an execution.
type stepSettings struct {
	RequiredFiles  string `json:"required_files,omitempty"`
	RequiredFields string `json:"required_fields,omitempty"`
	Reviewers      string `json:"reviewers,omitempty"`
	ChildTeam      string `json:"child_team,omitempty"`
	SignMode       string `json:"sign_mode,omitempty"`
}
type batchItem struct {
	Name string `json:"name"`
	Text string `json:"text,omitempty"`
}

func checklistLines(raw string) []string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
func (v stepSettings) validate() error {
	if v.SignMode != "" && v.SignMode != "any" && v.SignMode != "all" || v.ChildTeam != "" && !collaborationIDPattern.MatchString(v.ChildTeam) {
		return errors.New("Invalid workflow settings / 流程设置无效")
	}
	for _, raw := range []string{v.RequiredFiles, v.RequiredFields, v.Reviewers} {
		if len(raw) > 1800 || len(checklistLines(raw)) > 12 {
			return errors.New("Too many checklist entries / 清单内容过长")
		}
	}
	if len(checklistLines(v.Reviewers)) > 6 {
		return errors.New("Up to six independent reviewers / 最多六个独立评审")
	}
	return nil
}
func validateBatch(items []batchItem) bool {
	if len(items) > 100 {
		return false
	}
	total := 0
	for _, item := range items {
		total += len(item.Text) + len(item.Name)
		if strings.TrimSpace(item.Name) == "" || len(item.Name) > 300 || len(item.Text) > 16000 {
			return false
		}
	}
	return total <= 96000
}
func (s *Server) checkDelivery(run *collaborationRun, t *collaborationTask) []string {
	var missing []string
	for _, name := range checklistLines(t.RequiredFiles) {
		ok := false
		for _, file := range t.ArtifactFiles {
			key, found := strings.CutPrefix(file.Archive, run.ID+"/artifacts/")
			if !found || !validImageID(key) || !strings.EqualFold(file.Name, name) {
				continue
			}
			f, err := os.Open(filepath.Join(s.archiveDirectory(run.Group, run.ID), key))
			if err == nil {
				stat, e := f.Stat()
				f.Close()
				ok = e == nil && stat.Mode().IsRegular() && stat.Size() > 0
			}
			if ok {
				break
			}
		}
		if !ok {
			missing = append(missing, name)
		}
	}
	for _, field := range checklistLines(t.RequiredFields) {
		ok := false
		for _, line := range strings.Split(t.Result, "\n") {
			k, v, found := strings.Cut(strings.ReplaceAll(line, "：", ":"), ":")
			if found && strings.EqualFold(strings.TrimSpace(k), field) && strings.TrimSpace(v) != "" {
				ok = true
				break
			}
		}
		if !ok {
			missing = append(missing, field)
		}
	}
	return missing
}
func stepPrompt(run *collaborationRun, t *collaborationTask) string {
	var b strings.Builder
	if t.BatchIndex > 0 && t.BatchIndex <= len(run.Batch) {
		i := run.Batch[t.BatchIndex-1]
		fmt.Fprintf(&b, "\nBatch input / 本份材料：%s\n%s", i.Name, i.Text)
	}
	if t.RequiredFiles != "" {
		fmt.Fprintf(&b, "\nRequired downloadable file names / 必交归档文件名：\n%s", t.RequiredFiles)
	}
	if t.RequiredFields != "" {
		fmt.Fprintf(&b, "\nReport each field on its own line as label: value / 每项按 字段名：值 独占一行：\n%s", t.RequiredFields)
	}
	return b.String()
}

// The snapshot belongs to the draft. Catalog edits after draft creation do not change it.
func (s *Store) pinChildTeams(run *collaborationRun) error {
	pinned := maps.Clone(run.ChildTeams)
	for _, t := range run.Tasks {
		if err := t.stepSettings.validate(); err != nil {
			return err
		}
		id := t.ChildTeam
		if id == "" || pinned[id] != nil {
			continue
		}
		team, err := s.validChildTeam(id)
		if err != nil {
			return err
		}

		if pinned == nil {
			pinned = map[string]*fixedTeam{}
		}
		pinned[id] = team
	}
	run.ChildTeams = pinned
	return nil
}

func (s *Store) validChildTeam(id string) (*fixedTeam, error) {
	team := s.fixedTeamByID(id)
	if team == nil {
		return nil, errors.New("Child team is unavailable / 子小队不存在")
	}
	if team.Workflow != nil {
		for _, n := range team.Workflow.Tasks {
			if n.ChildTeam != "" {
				return nil, errors.New("Only one level of child teams is supported / 子小队仅支持一层")
			}
		}
	}
	return team, nil
}

func mappedSpec(n collaborationTaskSpec, prefix string) collaborationTaskSpec {
	if prefix == "" {
		return n
	}
	n.ID = prefix + n.ID
	n.Dependencies = slices.Clone(n.Dependencies)
	for i := range n.Dependencies {
		n.Dependencies[i] = prefix + n.Dependencies[i]
	}
	n.GateDependencies = slices.Clone(n.GateDependencies)
	for i := range n.GateDependencies {
		n.GateDependencies[i].GateID = prefix + n.GateDependencies[i].GateID
	}
	n.ThreadID = ""
	return n
}
func mappedGate(g collaborationGateSpec, prefix string) collaborationGateSpec {
	g.ID = prefix + g.ID
	g.SourceTaskID = prefix + g.SourceTaskID
	if g.RepairTaskID != "" {
		g.RepairTaskID = prefix + g.RepairTaskID
	}
	return g
}
func childWorkflow(t *fixedTeam) collaborationPlan {
	if t.Workflow != nil {
		return *t.Workflow
	}
	var plan collaborationPlan
	for i, m := range t.Members {
		if m.Profile.Role != "coordinator" {
			for j := 0; j < max(m.Count, 1); j++ {
				plan.Tasks = append(plan.Tasks, collaborationTaskSpec{ID: fmt.Sprintf("seat%d_%d", i, j), Title: m.Profile.Name, Role: m.Profile.Role, ProfileID: m.Profile.ID, ExecutionMode: m.ExecutionMode})
			}
		}
	}
	return plan
}
func (s *Server) expandSteps(run *collaborationRun) error {
	if err := s.store.pinChildTeams(run); err != nil {
		return err
	}
	orig, gates := run.Tasks, run.Gates
	run.TaskProfiles = maps.Clone(run.TaskProfiles)
	if run.TaskProfiles == nil {
		run.TaskProfiles = map[string]roleProfile{}
	}
	var nodes []collaborationTask
	var graph []collaborationGate
	ids := map[string]bool{}
	for batch := 0; batch < max(1, len(run.Batch)); batch++ {
		prefix := ""
		item := 0
		if len(run.Batch) > 0 {
			prefix = fmt.Sprintf("b%d_", batch+1)
			item = batch + 1
		}
		for _, g := range gates {
			graph = append(graph, newCollaborationGates([]collaborationGateSpec{mappedGate(g.collaborationGateSpec, prefix)})...)
		}
		for _, source := range orig {
			task := source
			task.collaborationTaskSpec = mappedSpec(source.collaborationTaskSpec, prefix)
			task.BatchIndex = item
			if p, ok := run.TaskProfiles[source.ID]; ok {
				run.TaskProfiles[task.ID] = p
			}
			if task.Schedule != nil && (item > 0 || task.stepSettings != (stepSettings{})) {
				return errors.New("Use an unscheduled step for this workflow / 此流程请使用非定时步骤")
			}
			if child := run.ChildTeams[task.ChildTeam]; child != nil {
				plan := childWorkflow(child)
				inner := "c" + hashToken(task.ID)[:12] + "_"
				var children []string
				for _, g := range plan.Gates {
					graph = append(graph, newCollaborationGates([]collaborationGateSpec{mappedGate(g, inner)})...)
				}
				for _, n := range plan.Tasks {
					n = mappedSpec(n, inner)
					n.DeviceID, n.ProjectID = task.DeviceID, task.ProjectID
					if len(n.Dependencies) == 0 {
						n.Dependencies = slices.Clone(task.Dependencies)
						n.DependencyMode = task.DependencyMode
					}
					n.GateDependencies = append(n.GateDependencies, task.GateDependencies...)
					key := n.ProfileID
					if key == "" {
						key = n.Role
					}
					for _, m := range child.Members {
						if m.Profile.ID == key {
							run.TaskProfiles[n.ID] = m.Profile
							n.ModelSelection = m.Model
							n.AssistantCLI = m.AssistantCLI
							if m.AssistantCLI != "" {
								n.ExecutionMode = "response"
								match := false
								for _, d := range s.visiblePoolLocked(run.Group) {
									if s.store.data.Devices[d.DeviceID].AssistantCLI == m.AssistantCLI {
										n.DeviceID = d.DeviceID
										n.ProjectID = ""
										match = true
										break
									}
								}
								if !match || (m.AssistantCLI == "muse" && run.AccessMode != collaborationFullAccess) {
									return errors.New("Child CLI terminal or access unavailable / 子小队 CLI 终端或权限不足")
								}
							}
						}
					}
					n.Detail = task.Detail + "\n" + n.Title
					sub := collaborationTask{collaborationTaskSpec: n, Status: "queued", BatchIndex: item}
					nodes = append(nodes, independentReviewSteps(run, &sub)...)
					nodes = append(nodes, sub)
					children = append(children, n.ID)
				}
				task.Dependencies = children
				task.JoinChildren = true
				task.DependencyMode = "all"
				task.Detail += "\nSummarize the child team's conclusions, files and outstanding work / 汇总子小队结论、文件与待办"
			}
			nodes = append(nodes, independentReviewSteps(run, &task)...)
			nodes = append(nodes, task)
			if len(nodes) > 512 {
				return errors.New("Workflow exceeds 512 expanded tasks / 展开后最多 512 项任务")
			}
		}
	}
	for _, t := range nodes {
		if ids[t.ID] {
			return errors.New("Expanded task ID conflict / 展开后任务编号冲突")
		}
		ids[t.ID] = true
	}
	run.Tasks, run.Gates = nodes, graph
	return nil
}
func independentReviewSteps(run *collaborationRun, t *collaborationTask) []collaborationTask {
	duties := checklistLines(t.Reviewers)
	if len(duties) == 0 {
		return nil
	}
	var independent []collaborationTask
	var refs []string
	for i, duty := range duties {
		n := t.collaborationTaskSpec
		n.ID = fmt.Sprintf("r%s_%d", hashToken(t.ID)[:12], i+1)
		n.Title = t.Title + " · " + duty
		n.Role, n.ProfileID, n.ThreadID, n.AssistantCLI = "reviewer", "", "", ""
		if p, ok := run.RoleProfiles[duty]; ok && p.Role != "coordinator" {
			n.Role, n.ProfileID = p.Role, duty
		}
		n.ExecutionMode = "response"
		n.stepSettings = stepSettings{}
		n.Detail = t.Detail + "\nReview independently as " + duty + ". Cite the source text or artifact version for each finding."
		independent = append(independent, collaborationTask{collaborationTaskSpec: n, Status: "queued", BatchIndex: t.BatchIndex, JoinChildren: t.JoinChildren, Blind: true})
		refs = append(refs, n.ID)
	}
	t.Dependencies = refs
	t.DependencyMode = "all"
	t.ThreadID = ""
	t.JoinChildren = false
	t.Detail += "\nCompare independent reviews. List agreements, disagreements, and the evidence for each. Send unresolved questions to the user."
	return independent
}

func (s *Server) applyDeliveryStatus(run *collaborationRun, task *collaborationTask) {
	if task.Status != "completed" || run.CancelRequested {
		return
	}
	if missing := s.checkDelivery(run, task); len(missing) > 0 {
		task.Status = "failed"
		task.Error = "Missing delivery / 缺少交付项：" + strings.Join(missing, ", ")
	} else if task.SignMode != "" {
		task.Status = "awaiting_signature"
		task.Signoff = nil
	}
}
