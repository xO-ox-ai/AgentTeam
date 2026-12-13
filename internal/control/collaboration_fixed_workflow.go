package control

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Only reusable graph fields enter a public template. Per-account targets,
// task instructions, schedules and execution history stay with the source run.
func workflowNode(task collaborationTaskSpec) collaborationTaskSpec {
	deps := slices.Clone(task.Dependencies)
	slices.Sort(deps)
	gates := slices.Clone(task.GateDependencies)
	slices.SortFunc(gates, func(a, b collaborationGateDependency) int { return cmp.Compare(a.GateID, b.GateID) })
	mode := task.DependencyMode
	if mode == "" {
		mode = "all"
	}
	profile := task.ProfileID
	if profile == task.Role {
		profile = ""
	}
	return collaborationTaskSpec{stepSettings: task.stepSettings, Criteria: task.Criteria, ID: task.ID, Title: task.Title, Role: task.Role, ProfileID: profile, ExecutionMode: task.ExecutionMode, Dependencies: deps, DependencyMode: mode, GateDependencies: gates}
}

func (t *fixedTeam) snapshotWorkflow(source *collaborationRun, limits map[string]int) (*collaborationPlan, error) {
	if len(source.Tasks) == 0 {
		return nil, errors.New("请先在来源协作中保存有效的流程草案")
	}
	graph := &collaborationPlan{Gates: collaborationGateSpecs(source.Gates)}
	for _, task := range source.Tasks {
		node := workflowNode(task.collaborationTaskSpec)
		for _, m := range t.Members {
			key := node.ProfileID
			if key == "" {
				key = node.Role
			}
			if m.Profile.ID == key && m.AssistantCLI != "" {
				node.ExecutionMode = "response"
			}
		}
		graph.Tasks = append(graph.Tasks, node)
	}
	roster := *t
	roster.AllowAdditionalRoles = false // Saved graph nodes must have a portable member profile.
	if issues := roster.validateTasks(graph.Tasks, false, nil); len(issues) > 0 {
		return nil, issues
	}
	for i, g := range graph.Gates {
		if n, ok := limits[g.ID]; ok {
			if g.Kind != "loop" {
				return nil, errors.New("只有返工循环可以设置返工次数")
			}
			graph.Gates[i].MaxAttempts = n
			delete(limits, g.ID)
		}
	}
	if len(limits) > 0 {
		return nil, errors.New("指定的返工循环不存在")
	}
	if err := validateCollaborationGates(graph.Tasks, newCollaborationGates(graph.Gates)); err != nil {
		return nil, err
	}
	return graph, nil
}

func (t *fixedTeam) importWorkflow(input *collaborationPlan) (*collaborationPlan, error) {
	if len(input.Tasks) < 1 || len(input.Tasks) > collaborationMaxTasks {
		return nil, errors.New("流程需要 1–12 个节点")
	}
	ids := map[string]bool{}
	for _, n := range input.Tasks {
		if err := n.stepSettings.validate(); err != nil {
			return nil, err
		}
		if !validReviewCriteria(n.Criteria) {
			return nil, fmt.Errorf("Invalid acceptance criteria / 验收项过长或过多")
		}
		if ids[n.ID] || !collaborationIDPattern.MatchString(n.ID) || strings.TrimSpace(n.Title) == "" || len(n.Title) > 300 {
			return nil, errors.New("流程节点 ID 重复、无效或缺少名称")
		}
		if n.ExecutionMode != "" && n.ExecutionMode != "response" && n.ExecutionMode != "workspace" || n.DependencyMode != "" && n.DependencyMode != "all" && n.DependencyMode != "any" {
			return nil, errors.New("流程执行方式或依赖方式无效")
		}
		ids[n.ID] = true
	}
	for _, n := range input.Tasks {
		seen := map[string]bool{}
		for _, dep := range n.Dependencies {
			if !ids[dep] || seen[dep] {
				return nil, errors.New("节点依赖不存在或重复")
			}
			seen[dep] = true
		}
	}
	source := collaborationRun{Tasks: newCollaborationTasks(input.Tasks), Gates: newCollaborationGates(input.Gates)}
	return t.snapshotWorkflow(&source, nil)
}

func (run *collaborationRun) parseWorkflowPlan(raw string) (collaborationPlan, error) {
	plan, err := parseCollaborationPlan(raw)
	if err != nil || run.FixedTeam == nil || run.FixedTeam.Workflow == nil {
		return plan, err
	}
	graph := run.FixedTeam.Workflow
	if !run.FixedTeam.AllowAdditionalRoles && len(plan.Tasks) != len(graph.Tasks) {
		return collaborationPlan{}, errors.New("草案节点数与固定流程不符")
	}
	byID := map[string]collaborationTaskSpec{}
	for _, task := range plan.Tasks {
		if _, exists := byID[task.ID]; exists {
			return collaborationPlan{}, errors.New("草案节点 ID 重复")
		}
		byID[task.ID] = task
	}
	extras := run.FixedTeam.extraWorkflowNodes(plan.Tasks)
	out := collaborationPlan{Gates: slices.Clone(graph.Gates)}
	for _, node := range graph.Tasks {
		task, ok := byID[node.ID]
		if !ok {
			return collaborationPlan{}, fmt.Errorf("草案缺少固定节点 %s", node.ID)
		}
		node.Detail, node.DeviceID, node.ProjectID = task.Detail, task.DeviceID, task.ProjectID
		if run.FixedTeam.AllowAdditionalRoles && node.DependencyMode != "any" {
			node.Dependencies = slices.Clone(node.Dependencies)
			for _, dep := range task.Dependencies {
				if extras[dep] {
					node.Dependencies = append(node.Dependencies, dep)
				}
			}
		}
		out.Tasks = append(out.Tasks, node)
	}
	for _, task := range plan.Tasks {
		if extras[task.ID] {
			out.Tasks = append(out.Tasks, task)
		}
	}
	return out, nil
}

func (t *fixedTeam) extraWorkflowNodes(tasks []collaborationTaskSpec) map[string]bool {
	extras := map[string]bool{}
	if t.AllowAdditionalRoles {
		for _, task := range tasks {
			extras[task.ID] = true
		}
		for _, node := range t.Workflow.Tasks {
			delete(extras, node.ID)
		}
	}
	return extras
}

func (t *fixedTeam) checkWorkflow(tasks []collaborationTaskSpec, gates []collaborationGate) error {
	if t == nil || t.Workflow == nil {
		return nil
	}
	graph := t.Workflow
	mismatch := collaborationValidationIssue{Field: "tasks", Message: "节点、依赖或判定与固定小队流程不符", Suggestion: "保留模板流程，可修改任务说明及本次执行终端。"}
	extras := t.extraWorkflowNodes(tasks)
	for _, task := range tasks {
		if !extras[task.ID] {
			continue
		}
		id := task.ProfileID
		if id == "" {
			id = task.Role
		}
		if slices.ContainsFunc(t.Members, func(m teamMember) bool { return m.Profile.ID == id }) {
			return mismatch
		}
	}
	if len(tasks)-len(extras) != len(graph.Tasks) || len(gates) != len(graph.Gates) {
		return mismatch
	}
	for _, want := range graph.Tasks {
		i := slices.IndexFunc(tasks, func(task collaborationTaskSpec) bool { return task.ID == want.ID })
		if i < 0 {
			return mismatch
		}
		got := workflowNode(tasks[i])
		if got.DependencyMode != "any" {
			got.Dependencies = slices.DeleteFunc(got.Dependencies, func(id string) bool { return extras[id] })
		}
		if got.stepSettings != want.stepSettings || got.Criteria != want.Criteria || got.Role != want.Role || got.ProfileID != want.ProfileID || got.Title != want.Title || got.ExecutionMode != want.ExecutionMode || got.DependencyMode != want.DependencyMode || !slices.Equal(got.Dependencies, want.Dependencies) || !slices.Equal(got.GateDependencies, want.GateDependencies) {
			return mismatch
		}
	}
	for _, want := range graph.Gates {
		if !slices.ContainsFunc(gates, func(g collaborationGate) bool { return g.collaborationGateSpec == want }) {
			return mismatch
		}
	}
	return nil
}
